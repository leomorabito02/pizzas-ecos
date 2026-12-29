import { StorageService } from '../core/storage.js';

function createMemoryStorage(throwOnSet = false) {
    const map = new Map();
    return {
        get length() { return map.size; },
        key(i) { return Array.from(map.keys())[i] ?? null; },
        getItem(k) { return map.has(k) ? map.get(k) : null; },
        setItem(k, v) {
            if (throwOnSet) throw new DOMException('QuotaExceededError', 'QuotaExceededError');
            map.set(k, String(v));
        },
        removeItem(k) { map.delete(k); },
        clear() { map.clear(); }
    };
}

describe('StorageService', () => {
    test('stores and retrieves non-sensitive UI preferences in localStorage', () => {
        // Arrange
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });

        // Act
        storage.setPreference('lastVendor', 'Juan');

        // Assert
        expect(storage.getPreference('lastVendor')).toBe('Juan');
        expect(storage.getPreference('missing', 'fallback')).toBe('fallback');
    });

    test('expires TTL cache entries automatically', () => {
        // Arrange
        let now = 1000;
        const storage = new StorageService({
            local: createMemoryStorage(),
            session: createMemoryStorage(),
            now: () => now
        });

        // Act
        storage.setCache('stats:10:1', { ok: true }, 5000);
        const beforeExpiry = storage.getCache('stats:10:1');
        now = 7000;
        const afterExpiry = storage.getCache('stats:10:1');

        // Assert
        expect(beforeExpiry).toEqual({ ok: true });
        expect(afterExpiry).toBeNull();
    });

    test('clears cache selectively by domain prefix', () => {
        // Arrange
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        storage.setCache('sales:10:1:', [1, 2], 60000);
        storage.setCache('products:list', ['muzza'], 60000);

        // Act
        storage.clearCacheByPrefix('sales:');

        // Assert
        expect(storage.getCache('sales:10:1:')).toBeNull();
        expect(storage.getCache('products:list')).toEqual(['muzza']);
    });

    test('handles session cart drafts and QuotaExceededError gracefully', () => {
        // Arrange
        const okStorage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const fullStorage = new StorageService({ local: createMemoryStorage(true), session: createMemoryStorage(true) });

        // Act
        okStorage.setDraft('sale_cart', [{ producto_id: 1, cantidad: 2 }]);
        const saved = okStorage.getDraft('sale_cart');
        okStorage.clearDraft('sale_cart');

        // Assert
        expect(saved).toEqual([{ producto_id: 1, cantidad: 2 }]);
        expect(okStorage.getDraft('sale_cart', [])).toEqual([]);
        expect(fullStorage.setCache('x', { a: 1 }, 1000)).toBe(false);
    });
});
