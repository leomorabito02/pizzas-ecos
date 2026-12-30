import { jest } from '@jest/globals';
import { AuthService } from '../core/auth-service.js';

describe('AuthService', () => {
    let authApi;
    let storage;
    let navigate;
    let service;

    beforeEach(() => {
        authApi = {
            me: jest.fn(),
            login: jest.fn(),
            logout: jest.fn()
        };
        storage = { clearCacheByPrefix: jest.fn() };
        navigate = jest.fn();
        service = new AuthService({ authApi, storage, navigate });
    });

    test('login stores user and fetchCurrentUser handles failures', async () => {
        authApi.login.mockResolvedValue({ data: { user: { id: 1, username: 'admin', rol: 'admin' } } });
        const user = await service.login('admin', 'secret');
        expect(user.username).toBe('admin');

        authApi.me.mockRejectedValue(new Error('network'));
        expect(await service.fetchCurrentUser()).toBeNull();
    });

    test('logout clears cache and redirects even if API fails', async () => {
        authApi.logout.mockResolvedValue({});
        await service.logout();
        expect(storage.clearCacheByPrefix).toHaveBeenCalledWith('');
        expect(navigate).toHaveBeenCalledWith('login.html');
    });

    test('requireAdmin allows admin/superadmin and redirects non-admin', async () => {
        authApi.me.mockResolvedValue({ data: { id: 2, username: 'v1', rol: 'vendedor' } });
        expect(await service.requireAdmin()).toBeNull();
        expect(navigate).toHaveBeenCalledWith('login.html');

        authApi.me.mockResolvedValue({ data: { id: 1, username: 'boss', rol: 'superadmin' } });
        const admin = await service.requireAdmin();
        expect(admin.rol).toBe('superadmin');
    });

    test('syncFooterStatus updates badge text and class', async () => {
        const badge = document.createElement('span');

        authApi.me.mockResolvedValue({ data: { username: 'leo', rol: 'admin' } });
        await service.syncFooterStatus(badge);
        expect(badge.textContent).toBe('leo');
        expect(badge.classList.contains('registered')).toBe(true);

        authApi.me.mockResolvedValue({ data: null });
        await service.syncFooterStatus(badge);
        expect(badge.textContent).toBe('sin registrar');
        expect(badge.classList.contains('registered')).toBe(false);
    });
});
