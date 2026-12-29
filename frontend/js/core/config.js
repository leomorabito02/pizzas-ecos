/**
 * Runtime frontend configuration.
 * All requests go same-origin via /api/v1 (proxied by Netlify in QA/PROD and server.py locally).
 */
export function createConfig(overrides = {}) {
    return Object.freeze({
        apiBaseURL: overrides.apiBaseURL || '/api/v1',
        requestTimeoutMs: overrides.requestTimeoutMs || 15000,
        cacheTTL: Object.freeze({
            data: 45_000,
            stats: 30_000,
            products: 45_000,
            vendors: 45_000,
            sales: 20_000,
            ...(overrides.cacheTTL || {})
        })
    });
}
