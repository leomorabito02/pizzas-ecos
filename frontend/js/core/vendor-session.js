const PREF_KEY = 'selectedVendor';

/**
 * VendorSessionService manages the active vendor identity stored in localStorage.
 * Stores non-sensitive UI preference { id, nombre } and validates it against the live vendor catalog.
 */
export class VendorSessionService {
    constructor({ storage }) {
        this._storage = storage;
    }

    getSelectedVendor() {
        const saved = this._storage.getPreference(PREF_KEY, null);
        if (!saved || typeof saved !== 'object') return null;
        const id = Number.parseInt(saved.id, 10);
        const nombre = typeof saved.nombre === 'string' ? saved.nombre.trim() : '';
        if (!id || id <= 0 || !nombre) return null;
        return { id, nombre };
    }

    setSelectedVendor(vendor) {
        if (!vendor) return null;
        const id = Number.parseInt(vendor.id, 10);
        const nombre = String(vendor.nombre || '').trim();
        if (!id || id <= 0 || !nombre) return null;
        const clean = { id, nombre };
        this._storage.setPreference(PREF_KEY, clean);
        return clean;
    }

    clearSelectedVendor() {
        this._storage.removePreference(PREF_KEY);
    }

    /**
     * Validates stored vendor against current backend catalog.
     * Refreshes name if renamed, or clears selection if vendor no longer exists.
     */
    resolveAgainstCatalog(vendedores = []) {
        const current = this.getSelectedVendor();
        if (!current) return null;

        const matchById = vendedores.find((v) => v.id === current.id);
        if (matchById) {
            if (matchById.nombre !== current.nombre) {
                return this.setSelectedVendor(matchById);
            }
            return current;
        }

        const matchByName = vendedores.find((v) => v.nombre === current.nombre);
        if (matchByName) {
            return this.setSelectedVendor(matchByName);
        }

        this.clearSelectedVendor();
        return null;
    }
}
