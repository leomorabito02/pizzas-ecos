import { getCookie } from './dom.js';

const CSRF_COOKIE_NAME = 'csrf_token';
const CSRF_HEADER_NAME = 'X-CSRF-Token';
const TRANSIENT_STATUSES = new Set([502, 503, 504]);
const DEFAULT_MAX_RETRIES = 2;
const DEFAULT_RETRY_BASE_MS = 350;

function defaultSleep(ms, signal) {
    return new Promise((resolve, reject) => {
        if (signal?.aborted) {
            reject(new DOMException('Request aborted', 'AbortError'));
            return;
        }
        const id = setTimeout(() => {
            signal?.removeEventListener('abort', onAbort);
            resolve();
        }, ms);
        const onAbort = () => {
            clearTimeout(id);
            reject(new DOMException('Request aborted', 'AbortError'));
        };
        signal?.addEventListener('abort', onAbort, { once: true });
    });
}

function isRetrySafe(method, headers) {
    if (method === 'GET' || method === 'HEAD' || method === 'OPTIONS' || method === 'PUT' || method === 'DELETE') {
        return true;
    }
    return Boolean(headers && (headers['X-Idempotency-Key'] || headers['x-idempotency-key']));
}

export class HttpError extends Error {
    constructor(message, status, code = null) {
        super(message);
        this.name = 'HttpError';
        this.status = status;
        this.code = code;
    }
}

/**
 * HttpClient centralizes same-origin cookie requests, CSRF double-submit header injection,
 * AbortController timeouts, transient 502/503/504 backoff retries, in-flight GET deduplication, and TTL SWR caching.
 */
export class HttpClient {
    constructor({
        config,
        storage,
        fetchImpl = (...args) => window.fetch(...args),
        onUnauthorized = null,
        cookieProvider = () => document.cookie,
        sleepImpl = defaultSleep,
        maxRetries = DEFAULT_MAX_RETRIES,
        retryBaseDelayMs = DEFAULT_RETRY_BASE_MS
    }) {
        this._config = config;
        this._storage = storage;
        this._fetch = fetchImpl;
        this._onUnauthorized = onUnauthorized;
        this._cookieProvider = cookieProvider;
        this._sleep = sleepImpl;
        this._maxRetries = maxRetries;
        this._retryBaseDelayMs = retryBaseDelayMs;
        this._inFlight = new Map();
    }

    async request(endpoint, options = {}) {
        const method = (options.method || 'GET').toUpperCase();
        const isRead = method === 'GET';
        const cacheKey = options.cacheKey || endpoint;
        const cacheTTL = options.cacheTTL ?? 0;

        if (isRead && cacheTTL > 0 && !options.bypassCache) {
            const cached = this._storage.getCache(cacheKey);
            if (cached !== null) {
                return cached;
            }
        }

        if (isRead && this._inFlight.has(cacheKey) && !options.signal) {
            return this._inFlight.get(cacheKey);
        }

        const execute = async () => {
            const externalSignal = options.signal;
            const headers = {
                Accept: 'application/json',
                ...(options.body ? { 'Content-Type': 'application/json' } : {}),
                ...(options.headers || {})
            };

            if (!isRead) {
                const csrfToken = getCookie(CSRF_COOKIE_NAME, this._cookieProvider());
                if (csrfToken) {
                    headers[CSRF_HEADER_NAME] = csrfToken;
                }
            }

            const maxAttempts = isRetrySafe(method, headers) ? (this._maxRetries + 1) : 1;

            for (let attempt = 1; attempt <= maxAttempts; attempt++) {
                const controller = new AbortController();
                const timeoutMs = options.timeoutMs || this._config.requestTimeoutMs;
                const timeoutId = setTimeout(() => controller.abort(), timeoutMs);

                const onExternalAbort = () => controller.abort();
                if (externalSignal) {
                    if (externalSignal.aborted) {
                        clearTimeout(timeoutId);
                        throw new DOMException('Request aborted', 'AbortError');
                    }
                    externalSignal.addEventListener('abort', onExternalAbort, { once: true });
                }

                try {
                    const response = await this._fetch(`${this._config.apiBaseURL}${endpoint}`, {
                        method,
                        headers,
                        body: options.body,
                        credentials: 'same-origin',
                        signal: controller.signal
                    });

                    if (TRANSIENT_STATUSES.has(response.status) && attempt < maxAttempts) {
                        clearTimeout(timeoutId);
                        externalSignal?.removeEventListener('abort', onExternalAbort);
                        await this._sleep(this._retryBaseDelayMs * Math.pow(2, attempt - 1), externalSignal);
                        continue;
                    }

                    const contentType = response.headers?.get?.('content-type') || '';
                    let payload = null;
                    if (contentType.includes('application/json')) {
                        payload = await response.json();
                    } else {
                        const text = await response.text();
                        payload = text ? { message: text } : null;
                    }

                    if (response.status === 401) {
                        this._storage.clearCacheByPrefix('');
                        if (typeof this._onUnauthorized === 'function' && !options.skipAuthRedirect) {
                            this._onUnauthorized();
                        }
                        throw new HttpError(payload?.message || 'Sesión expirada o no autorizada', 401, payload?.code);
                    }

                    if (response.status === 429) {
                        throw new HttpError(payload?.message || 'Demasiadas solicitudes. Intentá en unos segundos.', 429, payload?.code);
                    }

                    if (!response.ok) {
                        throw new HttpError(
                            payload?.message || payload?.error || `Error HTTP ${response.status}`,
                            response.status,
                            payload?.code
                        );
                    }

                    if (isRead && cacheTTL > 0) {
                        this._storage.setCache(cacheKey, payload, cacheTTL);
                    } else if (!isRead) {
                        const prefixes = options.invalidatePrefixes || [''];
                        prefixes.forEach((p) => this._storage.clearCacheByPrefix(p));
                    }

                    return payload;
                } catch (err) {
                    const isNetworkFailure = err instanceof TypeError;
                    if (isNetworkFailure && attempt < maxAttempts && !externalSignal?.aborted) {
                        clearTimeout(timeoutId);
                        externalSignal?.removeEventListener('abort', onExternalAbort);
                        await this._sleep(this._retryBaseDelayMs * Math.pow(2, attempt - 1), externalSignal);
                        continue;
                    }
                    throw err;
                } finally {
                    clearTimeout(timeoutId);
                    if (externalSignal) {
                        externalSignal.removeEventListener('abort', onExternalAbort);
                    }
                }
            }
        };

        const promise = execute();
        if (isRead && !options.signal) {
            this._inFlight.set(cacheKey, promise);
            const cleanup = () => this._inFlight.delete(cacheKey);
            promise.then(cleanup, cleanup);
        }
        return promise;
    }

    invalidateCache(prefixes = ['']) {
        prefixes.forEach((p) => this._storage.clearCacheByPrefix(p));
    }
}
