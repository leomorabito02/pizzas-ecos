const THEME_STORAGE_KEY = 'ecos:pref:theme';

/**
 * Reads persisted theme preference from localStorage (defaults to 'light').
 */
export function getSavedTheme(storage = typeof window !== 'undefined' ? window.localStorage : null) {
    if (!storage) return 'light';
    try {
        const raw = storage.getItem(THEME_STORAGE_KEY);
        if (raw === 'dark' || raw === '"dark"') return 'dark';
    } catch {
        // Ignore storage errors
    }
    return 'light';
}

/**
 * Applies the theme to <html data-theme="...">, updates theme-color meta, and syncs toggle UI.
 */
export function applyTheme(theme, doc = typeof document !== 'undefined' ? document : null) {
    const normalized = theme === 'dark' ? 'dark' : 'light';
    if (!doc) return normalized;

    if (normalized === 'dark') {
        doc.documentElement.setAttribute('data-theme', 'dark');
    } else {
        doc.documentElement.removeAttribute('data-theme');
    }

    const meta = doc.querySelector('meta[name="theme-color"]');
    if (meta) {
        meta.setAttribute('content', normalized === 'dark' ? '#0b1120' : '#084c75');
    }

    syncThemeToggleButtons(normalized, doc);
    return normalized;
}

/**
 * Persists theme preference in localStorage and applies it immediately.
 */
export function setTheme(theme, storage = typeof window !== 'undefined' ? window.localStorage : null, doc = typeof document !== 'undefined' ? document : null) {
    const normalized = theme === 'dark' ? 'dark' : 'light';
    if (storage) {
        try {
            storage.setItem(THEME_STORAGE_KEY, normalized);
        } catch {
            // Ignore quota/privacy mode errors
        }
    }
    return applyTheme(normalized, doc);
}

/**
 * Toggles between 'light' and 'dark' theme and persists the new choice.
 */
export function toggleTheme(storage = typeof window !== 'undefined' ? window.localStorage : null, doc = typeof document !== 'undefined' ? document : null) {
    const current = doc?.documentElement?.getAttribute('data-theme') === 'dark' ? 'dark' : getSavedTheme(storage);
    return setTheme(current === 'dark' ? 'light' : 'dark', storage, doc);
}

/**
 * Keeps all desktop & mobile theme toggle buttons visually synchronized.
 */
export function syncThemeToggleButtons(theme, doc = typeof document !== 'undefined' ? document : null) {
    if (!doc) return;
    const isDark = theme === 'dark';
    doc.querySelectorAll('[data-theme-toggle]').forEach((btn) => {
        btn.setAttribute('aria-pressed', String(isDark));
        btn.setAttribute('title', isDark ? 'Cambiar a modo claro' : 'Cambiar a modo oscuro');
        const iconNode = btn.querySelector('.material-symbols-outlined');
        if (iconNode) {
            iconNode.textContent = isDark ? 'light_mode' : 'dark_mode';
        }
        const labelNode = btn.querySelector('[data-theme-label]');
        if (labelNode) {
            labelNode.textContent = isDark ? 'Modo claro' : 'Modo oscuro';
        }
    });
}
