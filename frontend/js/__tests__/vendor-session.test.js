import { StorageService } from '../core/storage.js';
import { VendorSessionService } from '../core/vendor-session.js';
import { openVendorPickerModal } from '../ui/vendor-picker.js';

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

describe('VendorSessionService & Vendor Picker', () => {
    test('persists selected vendor in localStorage and resolves against catalog', () => {
        // Arrange
        const storage = new StorageService({ local: createMemoryStorage(), session: createMemoryStorage() });
        const svc = new VendorSessionService({ storage });

        // Act
        svc.setSelectedVendor({ id: 5, nombre: 'Juan Pérez' });
        const resolvedRenamed = svc.resolveAgainstCatalog([{ id: 5, nombre: 'Juan P.' }]);
        const resolvedMissing = svc.resolveAgainstCatalog([{ id: 9, nombre: 'Otro' }]);

        // Assert
        expect(resolvedRenamed).toEqual({ id: 5, nombre: 'Juan P.' });
        expect(resolvedMissing).toBeNull();
        expect(svc.getSelectedVendor()).toBeNull();
    });

    test('openVendorPickerModal renders vendors safely and resolves chosen vendor on click', async () => {
        // Arrange
        const promise = openVendorPickerModal({
            vendedores: [
                { id: 1, nombre: 'Ana <script>alert(1)</script>' },
                { id: 2, nombre: 'Beto' }
            ],
            allowCancel: false
        });

        // Act
        const buttons = document.querySelectorAll('.vendor-picker-option');
        expect(buttons.length).toBe(2);
        expect(buttons[0].querySelector('script')).toBeNull();
        buttons[1].click();
        const chosen = await promise;

        // Assert
        expect(chosen).toEqual({ id: 2, nombre: 'Beto' });
        expect(document.getElementById('vendorPickerOverlay')).toBeNull();
    });
});
