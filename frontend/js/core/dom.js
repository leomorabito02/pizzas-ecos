import { applyTheme, getSavedTheme, syncThemeToggleButtons, toggleTheme } from './theme.js';

/**
 * Safe DOM helpers that eliminate innerHTML XSS sinks and inline event handlers.
 */

export function clearChildren(node) {
    if (!node) return;
    while (node.firstChild) {
        node.firstChild.remove();
    }
}

const BOOLEAN_DOM_PROPS = new Set(['checked', 'disabled', 'selected']);

function applyDataset(node, datasetObj) {
    for (const [dk, dv] of Object.entries(datasetObj)) {
        if (dv !== undefined && dv !== null) {
            node.dataset[dk] = String(dv);
        }
    }
}

const SPECIAL_ATTR_HANDLERS = {
    className: (node, value) => { node.className = String(value); },
    text: (node, value) => { node.textContent = String(value); },
    dataset: (node, value) => { if (typeof value === 'object') applyDataset(node, value); },
    style: (node, value) => { if (typeof value === 'object') Object.assign(node.style, value); }
};

function applyElementAttr(node, key, value) {
    if (value === undefined || value === null || value === false) return;
    if (SPECIAL_ATTR_HANDLERS[key]) {
        SPECIAL_ATTR_HANDLERS[key](node, value);
        return;
    }
    if (key === 'value' && ('value' in node)) {
        node.value = String(value);
    } else if (BOOLEAN_DOM_PROPS.has(key) && (key in node)) {
        node[key] = Boolean(value);
    } else if (key.startsWith('on') && typeof value === 'function') {
        node.addEventListener(key.slice(2).toLowerCase(), value);
    } else {
        node.setAttribute(key, value === true ? '' : String(value));
    }
}

function appendElementChild(node, child) {
    if (child === undefined || child === null || child === false) return;
    if (typeof child === 'string' || typeof child === 'number') {
        node.appendChild(document.createTextNode(String(child)));
    } else {
        node.appendChild(child);
    }
}

/**
 * Creates a DOM element using safe textContent and explicit attributes/dataset.
 */
export function el(tag, attrs = {}, children = []) {
    const node = document.createElement(tag);

    for (const [key, value] of Object.entries(attrs || {})) {
        applyElementAttr(node, key, value);
    }

    const list = Array.isArray(children) ? children : [children];
    for (const child of list) {
        appendElementChild(node, child);
    }

    return node;
}

export function icon(name, style = null, title = null) {
    const attrs = { className: 'material-symbols-outlined', text: name };
    if (style) attrs.style = style;
    if (title) attrs.title = title;
    return el('span', attrs);
}

export function escapeHtml(str) {
    return String(str ?? '')
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#39;');
}

export function debounce(fn, waitMs = 180) {
    let timerId = null;
    return (...args) => {
        if (timerId !== null) clearTimeout(timerId);
        timerId = setTimeout(() => {
            timerId = null;
            fn(...args);
        }, waitMs);
    };
}

export function formatCurrency(amount) {
    const num = Number(amount) || 0;
    return new Intl.NumberFormat('es-AR', {
        style: 'currency',
        currency: 'ARS'
    }).format(num);
}

export function formatEstado(estado) {
    if (!estado) return 'Sin Pagar';
    const normalized = String(estado).replace(' ', '_');
    const map = {
        sin_pagar: 'Sin Pagar',
        pagada: 'Pagada',
        entregada: 'Entregada',
        cancelada: 'Cancelada'
    };
    return map[normalized] || 'Sin Pagar';
}

export function parseArgentinoFloat(value) {
    if (typeof value === 'number') return Number.isFinite(value) ? value : 0;
    if (!value) return 0;
    const str = String(value).trim().replace('$', '').replaceAll('.', '').replace(',', '.');
    return Number.parseFloat(str) || 0;
}

let fallbackIdSeq = 0;

export function generateIdempotencyKey() {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        return crypto.randomUUID();
    }
    if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
        const buf = new Uint32Array(2);
        crypto.getRandomValues(buf);
        return `idem-${Date.now().toString(36)}-${buf[0].toString(36)}${buf[1].toString(36)}`;
    }
    fallbackIdSeq += 1;
    return `idem-${Date.now().toString(36)}-${fallbackIdSeq.toString(36)}`;
}

export function getCookie(name, cookieSource = document.cookie) {
    const value = `; ${cookieSource || ''}`;
    const parts = value.split(`; ${name}=`);
    if (parts.length === 2) {
        return decodeURIComponent(parts.pop().split(';').shift());
    }
    return null;
}

const MORE_NAV_ITEMS = [
    { href: 'index.html', icon: 'add_circle', label: 'Nueva Venta' },
    { href: 'donacion.html', icon: 'volunteer_activism', label: 'Nueva Donación' },
    { href: 'mis-ventas.html', icon: 'person_pin', label: 'Mis Ventas' },
    { href: 'estadisticas.html', icon: 'bar_chart', label: 'Ventas Generales' },
    { href: 'entregas.html', icon: 'local_shipping', label: 'Entregas' },
    { href: 'login.html', icon: 'admin_panel_settings', label: 'Admin' }
];

function getCurrentPageFile() {
    if (typeof window === 'undefined' || !window.location) return 'index.html';
    const seg = window.location.pathname.split('/').pop() || 'index.html';
    return seg === '' ? 'index.html' : seg;
}

function createMoreNavBackdrop(moreBtn) {
    const currentFile = getCurrentPageFile();
    const isCurrentAdmin = currentFile === 'admin.html' || currentFile === 'login.html';

    const grid = el('div', { className: 'nav-more-grid' }, MORE_NAV_ITEMS.map((item) => {
        const isActive = item.href === currentFile || (item.href === 'login.html' && isCurrentAdmin);
        return el('a', {
            href: item.href,
            className: `nav-more-item${isActive ? ' active' : ''}`
        }, [
            icon(item.icon),
            el('span', { text: item.label })
        ]);
    }));

    const closeBtn = el('button', {
        type: 'button',
        className: 'nav-more-close',
        ariaLabel: 'Cerrar menú'
    }, [icon('close')]);

    const mobileThemeBtn = el('button', {
        type: 'button',
        className: 'nav-more-theme-btn',
        dataset: { themeToggle: 'mobile' },
        ariaPressed: 'false'
    }, [
        icon('dark_mode'),
        el('span', { dataset: { themeLabel: 'true' }, text: 'Modo oscuro' })
    ]);
    mobileThemeBtn.addEventListener('click', () => {
        toggleTheme();
    });

    const sheet = el('div', {
        className: 'nav-more-sheet',
        role: 'dialog',
        ariaModal: 'true',
        ariaLabel: 'Menú de navegación'
    }, [
        el('div', { className: 'nav-more-header' }, [
            el('span', { className: 'nav-more-title', text: 'Menú' }),
            closeBtn
        ]),
        grid,
        mobileThemeBtn
    ]);

    const backdrop = el('div', { id: 'navMoreBackdrop', className: 'nav-more-backdrop hidden' }, [sheet]);
    document.body.appendChild(backdrop);

    const closeDrawer = () => {
        backdrop.classList.add('hidden');
        moreBtn.setAttribute('aria-expanded', 'false');
        syncScrollLock();
    };

    closeBtn.addEventListener('click', closeDrawer);
    backdrop.addEventListener('click', (e) => {
        if (e.target === backdrop) closeDrawer();
    });
    document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && !backdrop.classList.contains('hidden')) {
            closeDrawer();
        }
    });
    return backdrop;
}

function initMoreNavDrawer() {
    if (typeof document === 'undefined') return;
    const moreBtn = document.querySelector('.nav-more-btn');
    if (!moreBtn || moreBtn.dataset.moreBound === 'true') return;
    moreBtn.dataset.moreBound = 'true';

    let backdrop = document.getElementById('navMoreBackdrop');
    if (!backdrop) {
        backdrop = createMoreNavBackdrop(moreBtn);
    }

    moreBtn.addEventListener('click', (e) => {
        e.preventDefault();
        const isHidden = backdrop.classList.contains('hidden');
        backdrop.classList.toggle('hidden', !isHidden);
        moreBtn.setAttribute('aria-expanded', String(isHidden));
        syncScrollLock();
    });
}

function initDesktopThemeToggle() {
    if (typeof document === 'undefined') return;
    const navbar = document.querySelector('.bottom-navbar');
    if (!navbar || navbar.querySelector('[data-theme-toggle="desktop"]')) return;

    const btn = el('button', {
        type: 'button',
        className: 'nav-btn nav-desktop-only nav-theme-btn',
        dataset: { themeToggle: 'desktop' },
        ariaLabel: 'Cambiar tema claro u oscuro',
        ariaPressed: 'false'
    }, [
        icon('dark_mode'),
        el('span', { dataset: { themeLabel: 'true' }, text: 'Oscuro' })
    ]);
    btn.addEventListener('click', () => toggleTheme());
    navbar.appendChild(btn);
}

const OVERLAY_LOCK_SELECTOR = [
    '.modal:not(.hidden)',
    '.nav-more-backdrop:not(.hidden)',
    '.vendor-picker-overlay:not(.hidden)',
    '.sidebar-overlay.open',
    '.loading-overlay:not(.hidden)'
].join(', ');

let scrollLockObserver = null;

/**
 * Synchronizes global page scroll locking based on whether any modal, drawer, or overlay is open.
 */
export function syncScrollLock(doc = typeof document !== 'undefined' ? document : null) {
    if (!doc?.documentElement || !doc?.body) return false;
    const hasOpenOverlay = Boolean(doc.querySelector(OVERLAY_LOCK_SELECTOR));
    doc.documentElement.classList.toggle('scroll-locked', hasOpenOverlay);
    doc.body.classList.toggle('scroll-locked', hasOpenOverlay);
    return hasOpenOverlay;
}

/**
 * Watches DOM additions, removals, and class toggles so every modal/overlay locks background scroll automatically.
 */
export function initGlobalScrollLock(doc = typeof document !== 'undefined' ? document : null) {
    if (!doc?.body || typeof MutationObserver === 'undefined') return;
    if (scrollLockObserver) {
        syncScrollLock(doc);
        return;
    }
    scrollLockObserver = new MutationObserver(() => syncScrollLock(doc));
    scrollLockObserver.observe(doc.body, {
        childList: true,
        subtree: true,
        attributes: true,
        attributeFilter: ['class']
    });
    syncScrollLock(doc);
}

export function preventActiveNavReload() {
    document.querySelectorAll('.nav-btn').forEach((btn) => {
        if (btn.classList.contains('nav-more-btn') || btn.dataset.themeToggle) return;
        btn.addEventListener('click', (e) => {
            if (btn.classList.contains('active') && !btn.dataset.tab) {
                e.preventDefault();
            }
        });
    });
    initMoreNavDrawer();
    initDesktopThemeToggle();
    initGlobalScrollLock();
    const current = applyTheme(getSavedTheme());
    syncThemeToggleButtons(current);
}

/**
 * Renders or removes a Material 3 closure / admin-bypass banner safely without innerHTML.
 */
export function renderClosureBanner(anchorEl, {
    visible = false,
    title = '',
    message = '',
    isAdminBypass = false,
    position = 'before',
    bannerId = 'featureClosureBanner'
} = {}) {
    if (typeof document === 'undefined') return null;
    const existing = document.getElementById(bannerId);
    if (!visible) {
        existing?.remove();
        return null;
    }
    if (!anchorEl?.parentElement) return null;

    const banner = el('div', {
        id: bannerId,
        className: isAdminBypass ? 'feature-closed-banner feature-closed-banner--admin' : 'feature-closed-banner',
        role: 'status',
        'aria-live': 'polite'
    }, [
        icon(isAdminBypass ? 'admin_panel_settings' : 'lock_clock'),
        el('div', { className: 'feature-closed-banner-body' }, [
            el('div', { className: 'feature-closed-banner-title', text: title }),
            message ? el('div', { className: 'feature-closed-banner-text', text: message }) : null
        ])
    ]);

    if (existing) {
        existing.replaceWith(banner);
    } else if (position === 'after') {
        anchorEl.parentElement.insertBefore(banner, anchorEl.nextSibling);
    } else {
        anchorEl.parentElement.insertBefore(banner, anchorEl);
    }
    return banner;
}
