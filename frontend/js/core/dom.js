/**
 * Safe DOM helpers that eliminate innerHTML XSS sinks and inline event handlers.
 */

export function clearChildren(node) {
    if (!node) return;
    while (node.firstChild) {
        node.removeChild(node.firstChild);
    }
}

/**
 * Creates a DOM element using safe textContent and explicit attributes/dataset.
 */
export function el(tag, attrs = {}, children = []) {
    const node = document.createElement(tag);

    for (const [key, value] of Object.entries(attrs || {})) {
        if (value === undefined || value === null || value === false) continue;
        if (key === 'className') {
            node.className = String(value);
        } else if (key === 'text') {
            node.textContent = String(value);
        } else if (key === 'dataset' && typeof value === 'object') {
            for (const [dk, dv] of Object.entries(value)) {
                if (dv !== undefined && dv !== null) {
                    node.dataset[dk] = String(dv);
                }
            }
        } else if (key === 'style' && typeof value === 'object') {
            Object.assign(node.style, value);
        } else if (key === 'value' && ('value' in node)) {
            node.value = String(value);
        } else if (key === 'checked' && ('checked' in node)) {
            node.checked = Boolean(value);
        } else if (key === 'disabled' && ('disabled' in node)) {
            node.disabled = Boolean(value);
        } else if (key === 'selected' && ('selected' in node)) {
            node.selected = Boolean(value);
        } else if (key.startsWith('on') && typeof value === 'function') {
            node.addEventListener(key.slice(2).toLowerCase(), value);
        } else if (value === true) {
            node.setAttribute(key, '');
        } else {
            node.setAttribute(key, String(value));
        }
    }

    const list = Array.isArray(children) ? children : [children];
    for (const child of list) {
        if (child === undefined || child === null || child === false) continue;
        if (typeof child === 'string' || typeof child === 'number') {
            node.appendChild(document.createTextNode(String(child)));
        } else {
            node.appendChild(child);
        }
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
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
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
    const str = String(value).trim().replace('$', '').replace(/\./g, '').replace(',', '.');
    return parseFloat(str) || 0;
}

export function getCookie(name, cookieSource = document.cookie) {
    const value = `; ${cookieSource || ''}`;
    const parts = value.split(`; ${name}=`);
    if (parts.length === 2) {
        return decodeURIComponent(parts.pop().split(';').shift());
    }
    return null;
}

export function preventActiveNavReload() {
    document.querySelectorAll('.nav-btn').forEach((btn) => {
        btn.addEventListener('click', (e) => {
            if (btn.classList.contains('active') && !btn.dataset.tab) {
                e.preventDefault();
            }
        });
    });
}
