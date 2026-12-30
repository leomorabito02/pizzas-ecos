import { jest } from '@jest/globals';
import {
    AuditApi,
    AuthApi,
    DataApi,
    DonationsApi,
    ProductsApi,
    SalesApi,
    UsersApi,
    VendorsApi
} from '../api/endpoints.js';

const mockConfig = {
    cacheTTL: { data: 1000, sales: 1000, stats: 1000, products: 1000, vendors: 1000 }
};

describe('API endpoints', () => {
    let http;

    beforeEach(() => {
        http = { request: jest.fn().mockResolvedValue({ ok: true }) };
    });

    test('AuthApi calls canonical auth routes', async () => {
        const api = new AuthApi(http);
        await api.login({ username: 'u', password: 'p' });
        await api.logout();
        await api.me();

        expect(http.request).toHaveBeenNthCalledWith(1, '/auth/login', expect.objectContaining({ method: 'POST', skipAuthRedirect: true }));
        expect(http.request).toHaveBeenNthCalledWith(2, '/auth/logout', expect.objectContaining({ method: 'POST' }));
        expect(http.request).toHaveBeenNthCalledWith(3, '/auth/me', expect.objectContaining({ method: 'GET', bypassCache: true }));
    });

    test('DataApi calls data, config, and clearDatabase routes', async () => {
        const api = new DataApi(http, mockConfig);
        await api.getInitialData();
        await api.getConfig();
        await api.updateConfig({ ventas_habilitadas: false });
        await api.clearDatabase();

        expect(http.request).toHaveBeenNthCalledWith(1, '/data', expect.objectContaining({ cacheKey: 'data:initial' }));
        expect(http.request).toHaveBeenNthCalledWith(2, '/config', expect.objectContaining({ cacheKey: 'config:event' }));
        expect(http.request).toHaveBeenNthCalledWith(3, '/config', expect.objectContaining({ method: 'PUT' }));
        expect(http.request).toHaveBeenNthCalledWith(4, '/limpiar-base-datos', expect.objectContaining({ method: 'POST' }));
    });

    test('SalesApi encodes filters, idempotency key, and routes', async () => {
        const api = new SalesApi(http, mockConfig);
        await api.create({ total: 100 }, { idempotencyKey: 'idem-1' });
        await api.update(7, { estado: 'pagada' });
        await api.getStatistics({ limit: 5, page: 2 });
        await api.listAll({ limit: 10, page: 1, vendedor: 'Ana', cliente: 'Luis' });
        await api.getByVendor({ vendedorId: 3, limit: 10, page: 1, cliente: 'Eva' });
        await api.getById(9, { vendedorId: 3 });
        await api.listDeliveries({ q: 'ana', estado: 'pendientes', tipoEntrega: 'retiro' });

        expect(http.request).toHaveBeenNthCalledWith(1, '/ventas', expect.objectContaining({
            method: 'POST',
            headers: { 'X-Idempotency-Key': 'idem-1' }
        }));
        expect(http.request).toHaveBeenNthCalledWith(2, '/ventas/7', expect.objectContaining({ method: 'PUT' }));
        expect(http.request).toHaveBeenNthCalledWith(3, '/ventas/estadisticas?limit=5&page=2', expect.any(Object));
        expect(http.request).toHaveBeenNthCalledWith(4, '/ventas/todas?limit=10&page=1&vendedor=Ana&cliente=Luis', expect.any(Object));
        expect(http.request).toHaveBeenNthCalledWith(5, '/ventas/vendedor?vendedor_id=3&limit=10&page=1&cliente=Eva', expect.any(Object));
        expect(http.request).toHaveBeenNthCalledWith(6, '/ventas/9?vendedor_id=3', expect.any(Object));
        expect(http.request).toHaveBeenNthCalledWith(7, '/ventas/entregas?q=ana&estado=pendientes&tipo_entrega=retiro', expect.any(Object));
    });

    test('ProductsApi and VendorsApi cover CRUD', async () => {
        const pApi = new ProductsApi(http, mockConfig);
        await pApi.list();
        await pApi.create({ tipo_pizza: 'Muzza' });
        await pApi.update(1, { tipo_pizza: 'Napo' });
        await pApi.delete(1);

        const vApi = new VendorsApi(http, mockConfig);
        await vApi.list();
        await vApi.create({ nombre: 'Leo' });
        await vApi.update(2, { nombre: 'Leo M' });
        await vApi.delete(2);

        expect(http.request).toHaveBeenCalledWith('/productos', expect.objectContaining({ method: 'POST' }));
        expect(http.request).toHaveBeenCalledWith('/productos/1', expect.objectContaining({ method: 'DELETE' }));
        expect(http.request).toHaveBeenCalledWith('/vendedores/2', expect.objectContaining({ method: 'PUT' }));
    });

    test('UsersApi, DonationsApi, and AuditApi cover all routes', async () => {
        const uApi = new UsersApi(http);
        await uApi.list();
        await uApi.create({ username: 'a' });
        await uApi.update(4, { rol: 'admin' });
        await uApi.setStatus(4, false);
        await uApi.delete(4);

        const dApi = new DonationsApi(http, mockConfig);
        await dApi.create({ monto: 500 }, { idempotencyKey: 'don-1' });
        await dApi.list({ limit: 15, page: 2 });
        await dApi.delete(8);

        const aApi = new AuditApi(http);
        await aApi.list({ usuarioId: 1, accion: 'LOGIN_SUCCESS', entidad: 'auth', limit: 20, page: 1 });

        expect(http.request).toHaveBeenCalledWith('/usuarios/4/estado', expect.objectContaining({ method: 'PUT' }));
        expect(http.request).toHaveBeenCalledWith('/donaciones', expect.objectContaining({ headers: { 'X-Idempotency-Key': 'don-1' } }));
        expect(http.request).toHaveBeenCalledWith('/audit-logs?limit=20&page=1&usuario_id=1&accion=LOGIN_SUCCESS&entidad=auth');
    });
});
