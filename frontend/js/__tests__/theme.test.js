import { getSavedTheme, setTheme, toggleTheme } from '../core/theme.js';

function createMemoryStorage() {
    const map = new Map();
    return {
        getItem(k) { return map.has(k) ? map.get(k) : null; },
        setItem(k, v) { map.set(k, String(v)); },
        removeItem(k) { map.delete(k); }
    };
}

function createFakeDoc() {
    const attrs = new Map();
    return {
        documentElement: {
            setAttribute(k, v) { attrs.set(k, v); },
            removeAttribute(k) { attrs.delete(k); },
            getAttribute(k) { return attrs.get(k) ?? null; }
        },
        querySelector() { return null; },
        querySelectorAll() { return []; }
    };
}

describe('Theme Manager (Light default + localStorage persistence)', () => {
    test('defaults to light when no preference is stored', () => {
        const storage = createMemoryStorage();
        expect(getSavedTheme(storage)).toBe('light');
    });

    test('toggles between light and dark, persists in localStorage, and updates data-theme', () => {
        const storage = createMemoryStorage();
        const doc = createFakeDoc();

        expect(toggleTheme(storage, doc)).toBe('dark');
        expect(getSavedTheme(storage)).toBe('dark');
        expect(doc.documentElement.getAttribute('data-theme')).toBe('dark');

        expect(toggleTheme(storage, doc)).toBe('light');
        expect(getSavedTheme(storage)).toBe('light');
        expect(doc.documentElement.getAttribute('data-theme')).toBeNull();

        setTheme('dark', storage, doc);
        expect(doc.documentElement.getAttribute('data-theme')).toBe('dark');
    });
});
