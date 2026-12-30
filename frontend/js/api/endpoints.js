/**
 * Canonical REST API repositories (zero legacy routes).
 * Each domain repository receives HttpClient and Config via constructor injection.
 */

export class AuthApi {
    constructor(http) {
        this._http = http;
    }

    login(credentials) {
        return this._http.request('/auth/login', {
            method: 'POST',
            body: JSON.stringify(credentials),
            skipAuthRedirect: true,
            invalidatePrefixes: ['']
        });
    }

    logout() {
        return this._http.request('/auth/logout', {
            method: 'POST',
            skipAuthRedirect: true,
            invalidatePrefixes: ['']
        });
    }

    me() {
        return this._http.request('/auth/me', {
            method: 'GET',
            skipAuthRedirect: true,
            bypassCache: true
        });
    }
}

export class DataApi {
    constructor(http, config) {
        this._http = http;
        this._config = config;
    }

    getInitialData({ bypassCache = false, signal = null } = {}) {
        return this._http.request('/data', {
            cacheKey: 'data:initial',
            cacheTTL: this._config.cacheTTL.data,
            bypassCache,
            signal
        });
    }

    getConfig({ bypassCache = false, signal = null } = {}) {
        return this._http.request('/config', {
            cacheKey: 'config:event',
            cacheTTL: this._config.cacheTTL.data,
            bypassCache,
            signal
        });
    }

    updateConfig(payload) {
        return this._http.request('/config', {
            method: 'PUT',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['config:', 'data:']
        });
    }

    clearDatabase() {
        return this._http.request('/limpiar-base-datos', {
            method: 'POST',
            invalidatePrefixes: ['']
        });
    }
}

export class SalesApi {
    constructor(http, config) {
        this._http = http;
        this._config = config;
    }

    create(payload, { idempotencyKey = null } = {}) {
        return this._http.request('/ventas', {
            method: 'POST',
            body: JSON.stringify(payload),
            headers: idempotencyKey ? { 'X-Idempotency-Key': idempotencyKey } : undefined,
            invalidatePrefixes: ['sales:', 'stats:', 'data:']
        });
    }

    update(id, payload) {
        return this._http.request(`/ventas/${encodeURIComponent(id)}`, {
            method: 'PUT',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['sales:', 'stats:', 'data:']
        });
    }

    getStatistics({ limit = 10, page = 1, bypassCache = false, signal = null } = {}) {
        const qs = `?limit=${encodeURIComponent(limit)}&page=${encodeURIComponent(page)}`;
        return this._http.request(`/ventas/estadisticas${qs}`, {
            cacheKey: `stats:${limit}:${page}`,
            cacheTTL: this._config.cacheTTL.stats,
            bypassCache,
            signal
        });
    }

    listAll({ limit = 10, page = 1, vendedor = '', cliente = '', bypassCache = false, signal = null } = {}) {
        let qs = `?limit=${encodeURIComponent(limit)}&page=${encodeURIComponent(page)}`;
        if (vendedor) {
            qs += `&vendedor=${encodeURIComponent(vendedor)}`;
        }
        if (cliente) {
            qs += `&cliente=${encodeURIComponent(cliente)}`;
        }
        return this._http.request(`/ventas/todas${qs}`, {
            cacheKey: `sales:${limit}:${page}:${vendedor}:${cliente}`,
            cacheTTL: this._config.cacheTTL.sales,
            bypassCache,
            signal
        });
    }

    getByVendor({ vendedorId, limit = 10, page = 1, cliente = '', bypassCache = false, signal = null } = {}) {
        let qs = `?vendedor_id=${encodeURIComponent(vendedorId)}&limit=${encodeURIComponent(limit)}&page=${encodeURIComponent(page)}`;
        if (cliente) {
            qs += `&cliente=${encodeURIComponent(cliente)}`;
        }
        return this._http.request(`/ventas/vendedor${qs}`, {
            cacheKey: `sales:vendor:${vendedorId}:${limit}:${page}:${cliente}`,
            cacheTTL: this._config.cacheTTL.sales,
            bypassCache,
            signal
        });
    }

    getById(id, { vendedorId = null, bypassCache = false, signal = null } = {}) {
        const qs = vendedorId ? `?vendedor_id=${encodeURIComponent(vendedorId)}` : '';
        return this._http.request(`/ventas/${encodeURIComponent(id)}${qs}`, {
            cacheKey: `sales:id:${id}:${vendedorId || 'any'}`,
            cacheTTL: this._config.cacheTTL.sales,
            bypassCache,
            signal
        });
    }

    listDeliveries({ q = '', estado = '', tipoEntrega = '', bypassCache = false, signal = null } = {}) {
        const params = new URLSearchParams();
        if (q) params.set('q', q);
        if (estado) params.set('estado', estado);
        if (tipoEntrega) params.set('tipo_entrega', tipoEntrega);
        const qs = params.toString() ? `?${params.toString()}` : '';
        return this._http.request(`/ventas/entregas${qs}`, {
            cacheKey: `sales:deliveries:${qs}`,
            cacheTTL: this._config.cacheTTL.sales,
            bypassCache,
            signal
        });
    }
}

export class ProductsApi {
    constructor(http, config) {
        this._http = http;
        this._config = config;
    }

    list({ bypassCache = false, signal = null } = {}) {
        return this._http.request('/productos', {
            cacheKey: 'products:list',
            cacheTTL: this._config.cacheTTL.products,
            bypassCache,
            signal
        });
    }

    create(payload) {
        return this._http.request('/productos', {
            method: 'POST',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['products:', 'data:', 'stats:']
        });
    }

    update(id, payload) {
        return this._http.request(`/productos/${encodeURIComponent(id)}`, {
            method: 'PUT',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['products:', 'data:', 'stats:']
        });
    }

    delete(id) {
        return this._http.request(`/productos/${encodeURIComponent(id)}`, {
            method: 'DELETE',
            invalidatePrefixes: ['products:', 'data:', 'stats:']
        });
    }
}

export class VendorsApi {
    constructor(http, config) {
        this._http = http;
        this._config = config;
    }

    list({ bypassCache = false, signal = null } = {}) {
        return this._http.request('/vendedores', {
            cacheKey: 'vendors:list',
            cacheTTL: this._config.cacheTTL.vendors,
            bypassCache,
            signal
        });
    }

    create(payload) {
        return this._http.request('/vendedores', {
            method: 'POST',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['vendors:', 'data:', 'stats:']
        });
    }

    update(id, payload) {
        return this._http.request(`/vendedores/${encodeURIComponent(id)}`, {
            method: 'PUT',
            body: JSON.stringify(payload),
            invalidatePrefixes: ['vendors:', 'data:', 'stats:']
        });
    }

    delete(id) {
        return this._http.request(`/vendedores/${encodeURIComponent(id)}`, {
            method: 'DELETE',
            invalidatePrefixes: ['vendors:', 'data:', 'stats:']
        });
    }
}

export class UsersApi {
    constructor(http) {
        this._http = http;
    }

    list({ signal = null } = {}) {
        return this._http.request('/usuarios', {
            method: 'GET',
            bypassCache: true,
            signal
        });
    }

    create(payload) {
        return this._http.request('/usuarios', {
            method: 'POST',
            body: JSON.stringify(payload),
            invalidatePrefixes: []
        });
    }

    update(id, payload) {
        return this._http.request(`/usuarios/${encodeURIComponent(id)}`, {
            method: 'PUT',
            body: JSON.stringify(payload),
            invalidatePrefixes: []
        });
    }

    setStatus(id, activo) {
        return this._http.request(`/usuarios/${encodeURIComponent(id)}/estado`, {
            method: 'PUT',
            body: JSON.stringify({ activo }),
            invalidatePrefixes: []
        });
    }

    delete(id) {
        return this._http.request(`/usuarios/${encodeURIComponent(id)}`, {
            method: 'DELETE',
            invalidatePrefixes: []
        });
    }
}

export class DonationsApi {
    constructor(http, config) {
        this._http = http;
        this._config = config;
    }

    create(payload, { idempotencyKey = null } = {}) {
        return this._http.request('/donaciones', {
            method: 'POST',
            body: JSON.stringify(payload),
            headers: idempotencyKey ? { 'X-Idempotency-Key': idempotencyKey } : undefined,
            invalidatePrefixes: ['stats:', 'donations:']
        });
    }

    list({ limit = 20, page = 1, bypassCache = false, signal = null } = {}) {
        const qs = `?limit=${encodeURIComponent(limit)}&page=${encodeURIComponent(page)}`;
        return this._http.request(`/donaciones${qs}`, {
            cacheKey: `donations:${limit}:${page}`,
            cacheTTL: this._config.cacheTTL.sales,
            bypassCache,
            signal
        });
    }

    delete(id) {
        return this._http.request(`/donaciones/${encodeURIComponent(id)}`, {
            method: 'DELETE',
            invalidatePrefixes: ['stats:', 'donations:']
        });
    }
}

export class AuditApi {
    constructor(http) {
        this._http = http;
    }

    list({ usuarioId = '', accion = '', entidad = '', limit = 20, page = 1 } = {}) {
        const params = new URLSearchParams();
        params.set('limit', String(limit));
        params.set('page', String(page));
        if (usuarioId) params.set('usuario_id', String(usuarioId));
        if (accion) params.set('accion', accion);
        if (entidad) params.set('entidad', entidad);
        return this._http.request(`/audit-logs?${params.toString()}`);
    }
}
