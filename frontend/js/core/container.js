import { createConfig } from './config.js';
import { StorageService } from './storage.js';
import { HttpClient } from './http-client.js';
import { AuthService } from './auth-service.js';
import { VendorSessionService } from './vendor-session.js';
import { AuthApi, DataApi, SalesApi, ProductsApi, VendorsApi, UsersApi, DonationsApi, AuditApi } from '../api/endpoints.js';

/**
 * Lightweight DI Composition Root.
 * Production pages call createAppContainer(); unit tests pass mock overrides cleanly.
 */
export function createAppContainer(overrides = {}) {
    const config = overrides.config || createConfig(overrides.configOverrides);
    const storage = overrides.storage || new StorageService();
    const navigate = overrides.navigate || ((url) => { window.location.href = url; });

    const http = overrides.http || new HttpClient({
        config,
        storage,
        fetchImpl: overrides.fetchImpl,
        cookieProvider: overrides.cookieProvider,
        onUnauthorized: overrides.onUnauthorized || (() => navigate('login.html'))
    });

    const authApi = overrides.authApi || new AuthApi(http);
    const dataApi = overrides.dataApi || new DataApi(http, config);
    const salesApi = overrides.salesApi || new SalesApi(http, config);
    const productsApi = overrides.productsApi || new ProductsApi(http, config);
    const vendorsApi = overrides.vendorsApi || new VendorsApi(http, config);
    const usersApi = overrides.usersApi || new UsersApi(http);
    const donationsApi = overrides.donationsApi || new DonationsApi(http, config);
    const auditApi = overrides.auditApi || new AuditApi(http);

    const auth = overrides.auth || new AuthService({ authApi, storage, navigate });
    const vendorSession = overrides.vendorSession || new VendorSessionService({ storage });

    return Object.freeze({
        config,
        storage,
        http,
        auth,
        vendorSession,
        api: Object.freeze({
            auth: authApi,
            data: dataApi,
            sales: salesApi,
            products: productsApi,
            vendors: vendorsApi,
            users: usersApi,
            donations: donationsApi,
            audit: auditApi
        })
    });
}
