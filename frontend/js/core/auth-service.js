/**
 * AuthService manages session state via backend HttpOnly SameSite=Lax cookies (/auth/me, /auth/login, /auth/logout).
 * The JWT itself is never readable by JavaScript or stored in localStorage/sessionStorage.
 */
export class AuthService {
    constructor({ authApi, storage, navigate = (url) => { window.location.href = url; } }) {
        this._authApi = authApi;
        this._storage = storage;
        this._navigate = navigate;
        this._currentUser = null;
    }

    async fetchCurrentUser() {
        try {
            const resp = await this._authApi.me();
            this._currentUser = resp?.data || null;
            return this._currentUser;
        } catch {
            this._currentUser = null;
            return null;
        }
    }

    async login(username, password) {
        const resp = await this._authApi.login({ username, password });
        this._currentUser = resp?.data?.user || null;
        return this._currentUser;
    }

    async logout() {
        try {
            await this._authApi.logout();
        } finally {
            this._currentUser = null;
            this._storage.clearCacheByPrefix('');
            this._navigate('login.html');
        }
    }

    static isAdminRole(rol) {
        return rol === 'admin' || rol === 'superadmin';
    }

    async requireAdmin() {
        const user = await this.fetchCurrentUser();
        if (!user || !AuthService.isAdminRole(user.rol)) {
            this._navigate('login.html');
            return null;
        }
        return user;
    }

    async syncFooterStatus(badgeEl) {
        if (!badgeEl) return null;
        const user = await this.fetchCurrentUser();
        if (user && user.username) {
            badgeEl.textContent = user.username;
            badgeEl.classList.add('registered');
        } else {
            badgeEl.textContent = 'sin registrar';
            badgeEl.classList.remove('registered');
        }
        return user;
    }
}
