import { clearChildren, el } from '../core/dom.js';

/**
 * Contextual Skeleton Loader builders (replaces full-screen blocking loading overlays).
 */

export function renderPosSkeletons(container, count = 6) {
    if (!container) return;
    clearChildren(container);
    const frag = document.createDocumentFragment();
    for (let i = 0; i < count; i++) {
        frag.appendChild(
            el('div', { className: 'skeleton-pos-card', 'aria-hidden': 'true' }, [
                el('div', { className: 'skeleton-block skeleton-line-md' }),
                el('div', { className: 'skeleton-block skeleton-line-sm' }),
                el('div', { className: 'skeleton-block skeleton-btn-row' })
            ])
        );
    }
    container.appendChild(frag);
}

export function renderStatCardsSkeletons(container, count = 4) {
    if (!container) return;
    clearChildren(container);
    const frag = document.createDocumentFragment();
    for (let i = 0; i < count; i++) {
        frag.appendChild(
            el('div', { className: 'skeleton-stat-card', 'aria-hidden': 'true' }, [
                el('div', { className: 'skeleton-block skeleton-line-sm' }),
                el('div', { className: 'skeleton-block skeleton-line-lg' }),
                el('div', { className: 'skeleton-block skeleton-line-sm' })
            ])
        );
    }
    container.appendChild(frag);
}

export function renderVendorCardsSkeletons(container, count = 3) {
    if (!container) return;
    clearChildren(container);
    const frag = document.createDocumentFragment();
    for (let i = 0; i < count; i++) {
        frag.appendChild(
            el('div', { className: 'skeleton-vendor-card', 'aria-hidden': 'true' }, [
                el('div', { className: 'skeleton-block skeleton-line-md' }),
                el('div', { className: 'skeleton-block skeleton-line-full' }),
                el('div', { className: 'skeleton-block skeleton-line-full' }),
                el('div', { className: 'skeleton-block skeleton-line-sm' })
            ])
        );
    }
    container.appendChild(frag);
}

export function renderTableRowsSkeletons(tbody, rows = 6, cols = 10) {
    if (!tbody) return;
    clearChildren(tbody);
    const frag = document.createDocumentFragment();
    for (let r = 0; r < rows; r++) {
        const tds = [];
        for (let c = 0; c < cols; c++) {
            tds.push(
                el('td', {}, [
                    el('div', { className: 'skeleton-block skeleton-table-cell' })
                ])
            );
        }
        frag.appendChild(el('tr', { 'aria-hidden': 'true' }, tds));
    }
    tbody.appendChild(frag);
}

export function renderTableBlockSkeleton(container, rows = 4, cols = 4) {
    if (!container) return;
    clearChildren(container);
    const tbody = el('tbody');
    renderTableRowsSkeletons(tbody, rows, cols);
    container.appendChild(el('table', { 'aria-hidden': 'true' }, [tbody]));
}
