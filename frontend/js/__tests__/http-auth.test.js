import { jest } from '@jest/globals';
import { createConfig } from '../core/config.js';
import { StorageService } from '../core/storage.js';
import { HttpClient } from '../core/http-client.js';
import { AuthService } from '../core/auth-service.js';
import { AuditApi, AuthApi, DonationsApi, SalesApi } from '../api/endpoints.js';

function createMemoryStorage() {
    const map = new Map();
    return {
        get length() { return map.size; },
        key(i) { return Array.from(map.keys())[i] ?? null; },
        getItem(k) { return map.has(k) ? map.get(k) : null; },
        setItem(k, v) { map.set(k, String(v)); },
        removeItem(k) { map.delete(k); }
    };
}

function mockJsonResponse(body, status = 200) {
    return {
        ok: status >= 200 && status < 300,
        status,
        headers: new Map([['content-type', 'application/json']]),
        json: async () => body,
        text: async () => JSON.stringify(body)
    };
}

describe('HttpClient & AuthService', () => {
    test('deduplicates concurrent GET requests and caches with TTL', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 200, data: { productos: [] } }));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });

        // Act
        const [r1, r2] = await Promise.all([
            client.request('/data', { cacheKey: 'data:initial', cacheTTL: 30000 }),
            client.request('/data', { cacheKey: 'data:initial', cacheTTL: 30000 })
        ]);
        const r3 = await client.request('/data', { cacheKey: 'data:initial', cacheTTL: 30000 });

        // Assert
        expect(fetchMock).toHaveBeenCalledTimes(1);
        expect(r1).toEqual(r2);
        expect(r3).toEqual(r1);
    });

    test('injects X-CSRF-Token header from csrf_token cookie on mutations and uses same-origin credentials', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 201, data: { id: 10 } }, 201));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({
            config: createConfig(),
            storage,
            fetchImpl: fetchMock,
            cookieProvider: () => 'csrf_token=tok_abc123'
        });
        const salesApi = new SalesApi(client, createConfig());

        // Act
        await salesApi.create({ vendedor: 'Juan', cliente: 'Ana', items: [] });

        // Assert
        expect(fetchMock).toHaveBeenCalledWith(
            '/api/v1/ventas',
            expect.objectContaining({
                method: 'POST',
                credentials: 'same-origin',
                headers: expect.objectContaining({
                    'Content-Type': 'application/json',
                    'X-CSRF-Token': 'tok_abc123'
                })
            })
        );
    });

    test('redirects to login.html on 401 and clears cached data', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ message: 'No autorizado' }, 401));
        const onUnauthorized = jest.fn();
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        storage.setCache('stats:10:1', { old: true }, 60000);

        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock, onUnauthorized });

        // Act & Assert
        await expect(client.request('/usuarios')).rejects.toThrow('No autorizado');
        expect(onUnauthorized).toHaveBeenCalledTimes(1);
        expect(storage.getCache('stats:10:1')).toBeNull();
    });

    test('AuthService.requireAdmin redirects non-admin users', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 200, data: { id: 2, username: 'vend', rol: 'vendedor' } }));
        const navigate = jest.fn();
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });
        const auth = new AuthService({ authApi: new AuthApi(client), storage, navigate });

        // Act
        const user = await auth.requireAdmin();

        // Assert
        expect(user).toBeNull();
        expect(navigate).toHaveBeenCalledWith('login.html');
    });

    test('DonationsApi.create posts to /api/v1/donaciones and invalidates stats cache', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 201, data: { id: 7 } }, 201));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        storage.setCache('stats:10:1', { cached: true }, 60000);
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });
        const donationsApi = new DonationsApi(client, createConfig());

        // Act
        await donationsApi.create({ monto: 1500, payment_method: 'efectivo' });

        // Assert
        expect(fetchMock).toHaveBeenCalledWith(
            '/api/v1/donaciones',
            expect.objectContaining({ method: 'POST' })
        );
        expect(storage.getCache('stats:10:1')).toBeNull();
    });

    test('AuthService.requireAdmin accepts superadmin and AuditApi.list builds filter query', async () => {
        // Arrange
        const fetchMock = jest.fn()
            .mockResolvedValueOnce(mockJsonResponse({ status: 200, data: { id: 1, username: 'boss', rol: 'superadmin' } }))
            .mockResolvedValueOnce(mockJsonResponse({ status: 200, data: [] }));
        const navigate = jest.fn();
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });
        const auth = new AuthService({ authApi: new AuthApi(client), storage, navigate });
        const auditApi = new AuditApi(client);

        // Act
        const user = await auth.requireAdmin();
        await auditApi.list({ accion: 'LOGIN_SUCCESS', entidad: 'auth', limit: 20, page: 1 });

        // Assert
        expect(user?.rol).toBe('superadmin');
        expect(navigate).not.toHaveBeenCalled();
        expect(fetchMock).toHaveBeenLastCalledWith(
            '/api/v1/audit-logs?limit=20&page=1&accion=LOGIN_SUCCESS&entidad=auth',
            expect.objectContaining({ method: 'GET' })
        );
    });

    test('SalesApi.listDeliveries requests /api/v1/ventas/entregas with filters', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 200, data: { resumen: {}, ventas: [] } }));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });
        const salesApi = new SalesApi(client, createConfig());

        // Act
        await salesApi.listDeliveries({ q: 'lucia', estado: 'pendientes' });

        // Assert
        expect(fetchMock).toHaveBeenCalledWith(
            '/api/v1/ventas/entregas?q=lucia&estado=pendientes',
            expect.objectContaining({ method: 'GET' })
        );
    });

    test('SalesApi.create forwards X-Idempotency-Key header when provided', async () => {
        // Arrange
        const fetchMock = jest.fn().mockResolvedValue(mockJsonResponse({ status: 201, data: { id: 55 } }, 201));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock });
        const salesApi = new SalesApi(client, createConfig());

        // Act
        await salesApi.create({ vendedor: 'Leo', cliente: 'Ana', items: [] }, { idempotencyKey: 'idem-key-12345678' });

        // Assert
        expect(fetchMock).toHaveBeenCalledWith(
            '/api/v1/ventas',
            expect.objectContaining({
                method: 'POST',
                headers: expect.objectContaining({
                    'X-Idempotency-Key': 'idem-key-12345678'
                })
            })
        );
    });

    test('retries transient 502/503 responses on GET and idempotent POST, but not plain POST', async () => {
        // Arrange
        const sleepMock = jest.fn().mockResolvedValue(undefined);
        const fetchMock = jest.fn()
            .mockResolvedValueOnce(mockJsonResponse({ message: 'Starting' }, 503))
            .mockResolvedValueOnce(mockJsonResponse({ message: 'Bad Gateway' }, 502))
            .mockResolvedValueOnce(mockJsonResponse({ status: 200, data: { ok: true } }, 200));
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const client = new HttpClient({ config: createConfig(), storage, fetchImpl: fetchMock, sleepImpl: sleepMock });

        // Act
        const res = await client.request('/data');

        // Assert
        expect(res).toEqual({ status: 200, data: { ok: true } });
        expect(fetchMock).toHaveBeenCalledTimes(3);
        expect(sleepMock).toHaveBeenCalledTimes(2);

        // Plain POST without X-Idempotency-Key must NOT retry on 503
        const postMock = jest.fn().mockResolvedValue(mockJsonResponse({ message: 'Down' }, 503));
        const postClient = new HttpClient({ config: createConfig(), storage, fetchImpl: postMock, sleepImpl: sleepMock });
        await expect(postClient.request('/ventas', { method: 'POST', body: '{}' })).rejects.toThrow('Down');
        expect(postMock).toHaveBeenCalledTimes(1);

        // POST WITH X-Idempotency-Key retries safely
        const idemPostMock = jest.fn()
            .mockResolvedValueOnce(mockJsonResponse({ message: 'Cold start' }, 503))
            .mockResolvedValueOnce(mockJsonResponse({ status: 201, data: { id: 88 } }, 201));
        const idemClient = new HttpClient({ config: createConfig(), storage, fetchImpl: idemPostMock, sleepImpl: sleepMock });
        const created = await idemClient.request('/ventas', {
            method: 'POST',
            body: '{}',
            headers: { 'X-Idempotency-Key': 'idem-retry-123456' }
        });
        expect(created).toEqual({ status: 201, data: { id: 88 } });
        expect(idemPostMock).toHaveBeenCalledTimes(2);
    });
});
