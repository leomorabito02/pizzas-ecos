const KEY_PREFIX = 'ecos:';

/**
 * StorageService enforces clear separation between:
 * - localStorage: non-sensitive UI preferences only (never tokens or PII)
 * - sessionStorage: ephemeral TTL caches and in-progress form drafts
 */
export class StorageService {
    constructor({ local = window.localStorage, session = window.sessionStorage, now = () => Date.now() } = {}) {
        this._local = local;
        this._session = session;
        this._now = now;
    }

    // ---- Preferences (localStorage, non-sensitive UI state only) ----

    getPreference(key, fallback = null) {
        try {
            const raw = this._local.getItem(`${KEY_PREFIX}pref:${key}`);
            return raw === null ? fallback : JSON.parse(raw);
        } catch {
            return fallback;
        }
    }

    setPreference(key, value) {
        try {
            this._local.setItem(`${KEY_PREFIX}pref:${key}`, JSON.stringify(value));
            return true;
        } catch {
            return false;
        }
    }

    removePreference(key) {
        try {
            this._local.removeItem(`${KEY_PREFIX}pref:${key}`);
        } catch {
            // Ignore storage errors in restricted browsing modes
        }
    }

    // ---- Ephemeral Cache (sessionStorage with TTL) ----

    getCache(key) {
        try {
            const raw = this._session.getItem(`${KEY_PREFIX}cache:${key}`);
            if (!raw) return null;
            const parsed = JSON.parse(raw);
            if (!parsed || typeof parsed.expiresAt !== 'number') {
                this.removeCache(key);
                return null;
            }
            if (this._now() > parsed.expiresAt) {
                this.removeCache(key);
                return null;
            }
            return parsed.data;
        } catch {
            return null;
        }
    }

    setCache(key, data, ttlMs = 30_000) {
        try {
            const payload = JSON.stringify({
                data,
                expiresAt: this._now() + ttlMs
            });
            this._session.setItem(`${KEY_PREFIX}cache:${key}`, payload);
            return true;
        } catch {
            // Evict cache entries on QuotaExceededError and retry once
            this.clearCacheByPrefix('');
            try {
                this._session.setItem(`${KEY_PREFIX}cache:${key}`, JSON.stringify({
                    data,
                    expiresAt: this._now() + ttlMs
                }));
                return true;
            } catch {
                return false;
            }
        }
    }

    removeCache(key) {
        try {
            this._session.removeItem(`${KEY_PREFIX}cache:${key}`);
        } catch {
            // Ignore
        }
    }

    clearCacheByPrefix(prefix = '') {
        try {
            const fullPrefix = `${KEY_PREFIX}cache:${prefix}`;
            const toRemove = [];
            for (let i = 0; i < this._session.length; i++) {
                const k = this._session.key(i);
                if (k && k.startsWith(fullPrefix)) {
                    toRemove.push(k);
                }
            }
            toRemove.forEach((k) => this._session.removeItem(k));
        } catch {
            // Ignore
        }
    }

    // ---- Session Drafts (sessionStorage, cleared on submit/logout) ----

    getDraft(key, fallback = null) {
        try {
            const raw = this._session.getItem(`${KEY_PREFIX}draft:${key}`);
            return raw === null ? fallback : JSON.parse(raw);
        } catch {
            return fallback;
        }
    }

    setDraft(key, value) {
        try {
            this._session.setItem(`${KEY_PREFIX}draft:${key}`, JSON.stringify(value));
            return true;
        } catch {
            return false;
        }
    }

    clearDraft(key) {
        try {
            this._session.removeItem(`${KEY_PREFIX}draft:${key}`);
        } catch {
            // Ignore
        }
    }
}
