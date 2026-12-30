import { clearChildren, debounce, el, icon, syncScrollLock } from '../core/dom.js';

/**
 * Renders the active vendor session bar ("Vendedor: <Nombre> · Cambiar") inside a mount container.
 */
export function renderActiveVendorBar(mountEl, vendor, onChangeClick) {
    if (!mountEl) return;
    clearChildren(mountEl);

    const nameText = vendor?.nombre || 'Sin seleccionar';
    const bar = el('div', { className: 'vendor-session-bar' }, [
        el('div', { className: 'vendor-session-info' }, [
            icon('badge', { fontSize: '20px' }),
            el('div', { className: 'vendor-session-text' }, [
                el('span', { className: 'vendor-session-label', text: 'Vendedor activo' }),
                el('strong', { className: 'vendor-session-name', text: nameText })
            ])
        ]),
        el('button', {
            type: 'button',
            className: 'vendor-switch-btn',
            onClick: onChangeClick
        }, [
            icon('swap_horiz', { fontSize: '18px' }),
            el('span', { text: 'Cambiar' })
        ])
    ]);

    mountEl.appendChild(bar);
}

/**
 * Opens an accessible Material Design 3 onboarding / switch-vendor modal.
 * Resolves with the chosen { id, nombre }, or null if dismissed when allowCancel=true.
 */
function buildVendorOptionButton(vendor, currentVendorId, onSelect) {
    const isCurrent = Boolean(currentVendorId && vendor.id === currentVendorId);
    return el('button', {
        type: 'button',
        className: `vendor-picker-option${isCurrent ? ' is-current' : ''}`,
        dataset: { vendorId: vendor.id },
        onClick: () => onSelect({ id: vendor.id, nombre: vendor.nombre })
    }, [
        icon(isCurrent ? 'check_circle' : 'person', { fontSize: '20px' }),
        el('span', { text: vendor.nombre })
    ]);
}

function buildVendorPickerHeader(allowCancel, onClose) {
    const title = allowCancel ? 'Cambiar vendedor' : '¡Bienvenido al sistema de Ventas de  ECOS!';
    const subtitle = allowCancel
        ? 'Seleccioná el vendedor activo'
        : 'Elegí tu nombre para empezar a registrar y ver tus ventas';

    const children = [
        el('div', { className: 'vendor-picker-title-wrap' }, [
            icon('waving_hand', { fontSize: '24px' }),
            el('div', {}, [
                el('h2', { text: title }),
                el('p', { text: subtitle })
            ])
        ])
    ];

    if (allowCancel) {
        children.push(
            el('button', {
                type: 'button',
                className: 'vendor-picker-close',
                'aria-label': 'Cerrar',
                text: '✕',
                onClick: onClose
            })
        );
    }

    return el('div', { className: 'vendor-picker-header' }, children);
}

export function openVendorPickerModal({ vendedores = [], currentVendorId = null, allowCancel = false }) {
    return new Promise((resolve) => {
        const existing = document.getElementById('vendorPickerOverlay');
        if (existing) existing.remove();

        const sorted = [...vendedores].sort((a, b) => (a.nombre || '').localeCompare(b.nombre || ''));

        const searchInput = el('input', {
            type: 'search',
            className: 'vendor-picker-search',
            placeholder: 'Buscar tu nombre...',
            'aria-label': 'Buscar vendedor'
        });

        const listEl = el('div', { className: 'vendor-picker-list', role: 'listbox' });

        function closeWith(result) {
            document.documentElement.classList.remove('vendor-picker-open');
            document.body.classList.remove('vendor-picker-open');
            overlay.remove();
            syncScrollLock();
            resolve(result);
        }

        function renderList(filterTerm = '') {
            clearChildren(listEl);
            const q = filterTerm.trim().toLowerCase();
            const matches = q
                ? sorted.filter((v) => (v.nombre || '').toLowerCase().includes(q))
                : sorted;

            if (matches.length === 0) {
                listEl.appendChild(el('p', { className: 'vendor-picker-empty', text: 'No se encontraron vendedores.' }));
                return;
            }

            const frag = document.createDocumentFragment();
            matches.forEach((v) => frag.appendChild(buildVendorOptionButton(v, currentVendorId, closeWith)));
            listEl.appendChild(frag);
        }

        searchInput.addEventListener('input', debounce((e) => renderList(e.target.value), 120));

        const dialog = el('div', { className: 'vendor-picker-card', role: 'dialog', 'aria-modal': 'true' }, [
            buildVendorPickerHeader(allowCancel, () => closeWith(null)),
            el('div', { className: 'vendor-picker-body' }, [searchInput, listEl])
        ]);

        const overlay = el('div', {
            id: 'vendorPickerOverlay',
            className: 'vendor-picker-overlay',
            onClick: (e) => {
                if (allowCancel && e.target === overlay) closeWith(null);
            }
        }, [dialog]);

        renderList('');
        document.documentElement.classList.add('vendor-picker-open');
        document.body.classList.add('vendor-picker-open');
        document.body.appendChild(overlay);
        syncScrollLock();
        searchInput.focus();
    });
}
