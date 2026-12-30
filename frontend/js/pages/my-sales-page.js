import { createAppContainer } from '../core/container.js';
import { AuthService } from '../core/auth-service.js';
import {
    clearChildren,
    debounce,
    el,
    formatCurrency,
    formatEstado,
    icon,
    parseArgentinoFloat,
    preventActiveNavReload,
    renderClosureBanner
} from '../core/dom.js';
import { showToast } from '../ui/feedback.js';
import { createSaleEditModal } from '../ui/sale-edit-modal.js';
import { renderTableRowsSkeletons } from '../ui/skeletons.js';
import { openVendorPickerModal, renderActiveVendorBar } from '../ui/vendor-picker.js';

const PREF_MY_LIMIT = 'mySalesPageLimit';

function setTextById(id, val) {
    const node = document.getElementById(id);
    if (node) node.textContent = String(val);
}

function formatPaymentMethodLabel(method) {
    if (method === 'efectivo') return 'Efectivo';
    if (method === 'transferencia') return 'Transferencia';
    return method || 'Otro';
}

function buildProductBreakdownCard({ title, iconName, badgeText, items, emptyText, accent }) {
    const maxVal = Math.max(1, ...items.map((p) => p.cantidad || 0));
    const qtyClass = accent ? 'resumen-prod-qty resumen-prod-qty-accent' : 'resumen-prod-qty';
    const barClass = accent ? 'resumen-prod-bar-fill resumen-prod-bar-accent' : 'resumen-prod-bar-fill';

    const bodyRows = items.length > 0
        ? items.map((p) => {
            const pct = Math.round(((p.cantidad || 0) / maxVal) * 100);
            const qtyLabel = accent ? `${p.cantidad} u.` : String(p.cantidad);
            return el('div', { className: 'resumen-prod-row' }, [
                el('div', { className: 'resumen-prod-top' }, [
                    el('span', { className: 'resumen-prod-name', text: p.nombre }),
                    el('span', { className: qtyClass, text: qtyLabel })
                ]),
                el('div', { className: 'resumen-prod-bar' }, [
                    el('div', { className: barClass, style: { width: `${pct}%` } })
                ])
            ]);
        })
        : [el('div', { className: 'resumen-list-empty', text: emptyText })];

    return el('div', { className: 'resumen-list-card' }, [
        el('div', { className: 'resumen-list-header' }, [
            el('span', {}, [icon(iconName), title]),
            el('span', { className: 'resumen-list-badge', text: badgeText })
        ]),
        el('div', { className: 'resumen-list-body' }, bodyRows)
    ]);
}

function renderMyProductsSummary(productosListEl, r) {
    if (!productosListEl) return;
    clearChildren(productosListEl);
    const prods = r.productos_vendidos || [];
    const desglose = r.productos_desglosados || [];
    const totalItemsVendidos = prods.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const totalUnidades = desglose.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const itemsLabel = totalItemsVendidos === 1 ? 'ítem' : 'ítems';

    productosListEl.appendChild(buildProductBreakdownCard({
        title: ' Productos Individuales',
        iconName: 'list_alt',
        badgeText: `${totalUnidades} u.`,
        items: desglose,
        emptyText: 'Sin productos individuales aún',
        accent: true
    }));
    productosListEl.appendChild(buildProductBreakdownCard({
        title: ' Ventas por Ítem (Incluye Combos)',
        iconName: 'inventory_2',
        badgeText: `${totalItemsVendidos} ${itemsLabel}`,
        items: prods,
        emptyText: 'Todavía no registraste ventas.',
        accent: false
    }));
}

function renderMyDebtors(deudoresListEl, deudores, editingDisabled) {
    if (!deudoresListEl) return;
    clearChildren(deudoresListEl);
    if (deudores.length === 0) {
        deudoresListEl.appendChild(
            el('div', { className: 'vendedor-pagado-completo', style: { display: 'flex', alignItems: 'center', gap: '6px' } }, [
                icon('check_circle', { color: '#16a34a' }),
                '¡Excelente! No tenés ventas pendientes de cobro.'
            ])
        );
        return;
    }

    const frag = document.createDocumentFragment();
    deudores.forEach((d) => {
        const metodoLabel = formatPaymentMethodLabel(d.payment_method);
        frag.appendChild(
            el('div', {
                className: 'debtor-action-row',
                dataset: { editSaleId: d.venta_id },
                role: 'button',
                tabindex: 0
            }, [
                el('div', { className: 'debtor-action-meta' }, [
                    el('strong', { text: d.cliente || 'Sin cliente' }),
                    el('small', { text: `Venta #${d.venta_id} · ${metodoLabel}` })
                ]),
                el('div', { className: 'debtor-action-right' }, [
                    el('span', { className: 'debtor-amount', text: `$${parseArgentinoFloat(d.total).toFixed(2)}` }),
                    el('button', {
                        type: 'button',
                        className: 'btn-editar',
                        disabled: editingDisabled,
                        dataset: { editSaleId: d.venta_id },
                        text: 'Editar'
                    })
                ])
            ])
        );
    });
    deudoresListEl.appendChild(frag);
}

function renderMySummary(r, productosListEl, deudoresListEl, editingDisabled) {
    if (!r) return;
    setTextById('myTotalVentas', r.ventas_totales || 0);
    setTextById('myVentasCobradas', r.ventas_pagadas || 0);
    setTextById('myVentasPendientes', r.ventas_sin_pagar || 0);
    setTextById('myVentasEntregadas', r.ventas_entregadas || 0);
    setTextById('myTotalDelivery', r.total_delivery || 0);
    setTextById('myTotalRetiro', r.total_retiro || 0);

    setTextById('myMontoCobrado', formatCurrency(r.pagado || 0));
    setTextById('myTotalVendidoTag', `Total vendido: ${formatCurrency(r.total || 0)}`);
    setTextById('myCobradoEfectivo', formatCurrency(r.pagado_efectivo || 0));
    setTextById('myCobradoTransf', formatCurrency(r.pagado_transferencia || 0));

    setTextById('myMontoPendiente', formatCurrency(r.deuda || 0));
    setTextById('myPendienteEfectivo', formatCurrency(r.deuda_efectivo || 0));
    setTextById('myPendienteTransf', formatCurrency(r.deuda_transferencia || 0));

    renderMyProductsSummary(productosListEl, r);
    renderMyDebtors(deudoresListEl, r.deudores || [], editingDisabled);
}

function filterMySales(ventas, estadoVal, entregaVal) {
    return ventas.filter((v) => {
        if (estadoVal && v.estado !== estadoVal) return false;
        if (entregaVal === 'delivery' && v.tipo_entrega !== 'delivery' && v.tipo_entrega !== 'envio') return false;
        return !(entregaVal === 'retiro' && v.tipo_entrega !== 'retiro');
    });
}

function formatSaleItemLabel(it, productosCatalog) {
    const found = productosCatalog.find((pr) => pr.id === it.product_id);
    const name = found ? found.tipo_pizza : (it.tipo || `Producto #${it.product_id}`);
    return `${it.cantidad}x ${name}`;
}

function buildMySaleRow(v, productosCatalog, editingDisabled) {
    const itemsSummary = Array.isArray(v.items) && v.items.length > 0
        ? v.items.map((it) => formatSaleItemLabel(it, productosCatalog)).join(', ')
        : 'Sin items';

    const estadoClass = !v.estado || v.estado === 'sin_pagar' ? 'sin-pagar' : String(v.estado).replace('_', '-');
    const pagoIcon = v.payment_method === 'efectivo'
        ? icon('payments', null, 'Efectivo')
        : icon('account_balance', null, 'Transferencia');
    const entregaIcon = v.tipo_entrega === 'envio' || v.tipo_entrega === 'delivery'
        ? icon('local_shipping', null, 'Delivery')
        : icon('storefront', null, 'Retiro');

    return el('tr', {
        className: 'sale-row-clickable',
        dataset: { editSaleId: v.id },
        role: 'button',
        tabindex: 0
    }, [
        el('td', { text: String(v.id) }),
        el('td', { text: v.cliente || '' }),
        el('td', { text: v.telefono_cliente ? String(v.telefono_cliente) : '-' }),
        el('td', { style: { fontSize: '12px' }, text: itemsSummary }),
        el('td', {}, [el('strong', { text: `$${parseArgentinoFloat(v.total).toFixed(2)}` })]),
        el('td', {}, [el('span', { className: `estado-badge ${estadoClass}`, text: formatEstado(v.estado) })]),
        el('td', {}, [pagoIcon]),
        el('td', {}, [entregaIcon]),
        el('td', { className: 'col-acciones' }, [
            el('button', {
                type: 'button',
                className: 'btn-editar',
                disabled: editingDisabled,
                dataset: { editSaleId: v.id },
                text: 'Editar'
            })
        ])
    ]);
}

function renderMySalesTable(tbody, state, filtroEstado, filtroEntrega) {
    if (!tbody) return;
    clearChildren(tbody);

    const ventas = filterMySales(state.dashboard?.ventas || [], filtroEstado?.value || '', filtroEntrega?.value || '');
    if (ventas.length === 0) {
        tbody.appendChild(
            el('tr', {}, [
                el('td', { colspan: 9, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No tenés ventas para mostrar con estos filtros' })
            ])
        );
        return;
    }

    const frag = document.createDocumentFragment();
    ventas.forEach((v) => frag.appendChild(buildMySaleRow(v, state.productosCatalog, state.editingDisabled)));
    tbody.appendChild(frag);
}

function updateMyPaginationUI(state) {
    setTextById('myCurrentPageDisplay', `Página ${state.currentPage}`);
    const prev = document.getElementById('myBtnPrevPage');
    const next = document.getElementById('myBtnNextPage');
    if (prev) {
        prev.disabled = state.currentPage <= 1;
        prev.classList.toggle('disabled', state.currentPage <= 1);
    }
    if (next) {
        const hasLess = (state.dashboard?.ventas || []).length < state.currentLimit;
        next.disabled = hasLess;
        next.classList.toggle('disabled', hasLess);
    }
}

function applyMyEditingAvailability(state, vendorBarMount, cfg = {}, user = null) {
    const enabled = cfg.edicion_ventas_habilitada !== false;
    const isAdmin = Boolean(user && AuthService.isAdminRole(user.rol));
    const customMsg = (cfg.mensaje_cierre || '').trim();
    state.closureMessage = customMsg || 'La edición de ventas y entregas se encuentra temporalmente deshabilitada.';
    state.editingDisabled = !enabled && !isAdmin;

    const anchor = vendorBarMount || document.querySelector('.my-sales-section');
    if (!enabled) {
        renderClosureBanner(anchor, {
            visible: true,
            position: vendorBarMount ? 'after' : 'before',
            isAdminBypass: isAdmin,
            title: isAdmin
                ? 'Edición de ventas pausada para vendedores'
                : 'Edición de ventas temporalmente pausada',
            message: isAdmin
                ? 'Podés seguir editando ventas porque tenés una sesión de administrador activa.'
                : state.closureMessage
        });
    } else {
        renderClosureBanner(anchor, { visible: false });
    }
}

function bindMySalesEvents(dom, state, storage, callbacks) {
    dom.tbody?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-edit-sale-id]');
        if (btn) callbacks.openEdit(Number.parseInt(btn.dataset.editSaleId, 10));
    });

    dom.deudoresListEl?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-edit-sale-id]');
        if (btn) callbacks.openEdit(Number.parseInt(btn.dataset.editSaleId, 10));
    });

    const debouncedClienteSearch = debounce(() => {
        state.currentPage = 1;
        callbacks.updatePagination();
        callbacks.loadDashboard();
    }, 250);

    dom.filtroCliente?.addEventListener('input', () => {
        dom.clearClienteBtn?.classList.toggle('hidden', !dom.filtroCliente.value.trim());
        debouncedClienteSearch();
    });
    dom.clearClienteBtn?.addEventListener('click', () => {
        if (dom.filtroCliente) {
            dom.filtroCliente.value = '';
            dom.filtroCliente.focus();
        }
        dom.clearClienteBtn.classList.add('hidden');
        state.currentPage = 1;
        callbacks.updatePagination();
        callbacks.loadDashboard();
    });

    dom.filtroEstado?.addEventListener('change', callbacks.renderSalesTable);
    dom.filtroEntrega?.addEventListener('change', callbacks.renderSalesTable);

    document.getElementById('myBtnPrevPage')?.addEventListener('click', () => {
        if (state.currentPage <= 1) return;
        state.currentPage -= 1;
        callbacks.updatePagination();
        callbacks.loadDashboard();
    });
    document.getElementById('myBtnNextPage')?.addEventListener('click', () => {
        if ((state.dashboard?.ventas || []).length !== state.currentLimit) return;
        state.currentPage += 1;
        callbacks.updatePagination();
        callbacks.loadDashboard();
    });
    dom.filtroLimit?.addEventListener('change', (e) => {
        state.currentLimit = Number.parseInt(e.target.value, 10) || 10;
        storage.setPreference(PREF_MY_LIMIT, state.currentLimit);
        state.currentPage = 1;
        callbacks.updatePagination();
        callbacks.loadDashboard();
    });
}

async function openMySaleEditor(saleId, state, api, editModal) {
    if (state.editingDisabled) {
        showToast(state.closureMessage, 'warning');
        return;
    }
    let venta = (state.dashboard?.ventas || []).find((v) => v.id === saleId);
    if (!venta) {
        try {
            const resp = await api.sales.getById(saleId, { vendedorId: state.activeVendor?.id || null });
            venta = resp?.data || resp || null;
        } catch (err) {
            showToast(`No se pudo cargar la venta #${saleId}: ${err.message}`, 'error');
            return;
        }
    }
    if (!venta) {
        showToast(`No se encontró la venta #${saleId}`, 'error');
        return;
    }
    editModal.open({
        venta,
        productos: state.productosCatalog,
        clientes: state.dashboard?.clientes || [],
        vendedorId: state.activeVendor?.id || null
    });
}

async function fetchAndRenderVendorDashboard(dom, state, api, callbacks, bypassCache = false) {
    if (!state.activeVendor) return;
    state.abortController?.abort();
    state.abortController = new AbortController();

    renderTableRowsSkeletons(dom.tbody, Math.min(state.currentLimit, 6), 9);

    try {
        const resp = await api.sales.getByVendor({
            vendedorId: state.activeVendor.id,
            limit: state.currentLimit,
            page: state.currentPage,
            cliente: (dom.filtroCliente?.value || '').trim(),
            bypassCache,
            signal: state.abortController.signal
        });
        state.dashboard = resp?.data || resp || null;
        callbacks.renderSummary();
        callbacks.renderSalesTable();
        callbacks.updatePagination();
    } catch (err) {
        if (err.name === 'AbortError') return;
        showToast(`Error cargando tus ventas: ${err.message}`, 'error');
    }
}

async function bootstrapMySalesPage(dom, state, container, callbacks) {
    const { api, auth, vendorSession } = container;
    renderTableRowsSkeletons(dom.tbody, 5, 9);
    try {
        const [vendorsResp, productsResp, configResp, currentUser] = await Promise.all([
            api.vendors.list(),
            api.products.list(),
            api.data.getConfig({ bypassCache: true }).catch(() => null),
            dom.footerBadge ? auth.syncFooterStatus(dom.footerBadge) : auth.fetchCurrentUser()
        ]);
        state.vendedoresCatalog = Array.isArray(vendorsResp) ? vendorsResp : (vendorsResp?.data || []);
        state.productosCatalog = Array.isArray(productsResp) ? productsResp : (productsResp?.data || []);
        applyMyEditingAvailability(state, dom.vendorBarMount, configResp?.data || configResp || {}, currentUser);

        state.activeVendor = vendorSession.resolveAgainstCatalog(state.vendedoresCatalog);
        if (!state.activeVendor && state.vendedoresCatalog.length > 0) {
            const chosen = await openVendorPickerModal({ vendedores: state.vendedoresCatalog, allowCancel: false });
            state.activeVendor = vendorSession.setSelectedVendor(chosen);
        }

        renderActiveVendorBar(dom.vendorBarMount, state.activeVendor, callbacks.onSwitchVendor);
        await callbacks.loadDashboard();
    } catch (err) {
        showToast(`Error inicializando Mis Ventas: ${err.message}`, 'error');
    }
}

export function initMySalesPage(container = createAppContainer()) {
    const { api, storage, vendorSession } = container;

    const state = {
        activeVendor: null,
        vendedoresCatalog: [],
        productosCatalog: [],
        dashboard: null,
        currentPage: 1,
        currentLimit: storage.getPreference(PREF_MY_LIMIT, 10) || 10,
        abortController: null,
        editingDisabled: false,
        closureMessage: 'La edición de ventas y entregas se encuentra temporalmente deshabilitada.'
    };

    const dom = {
        vendorBarMount: document.getElementById('activeVendorBarMount'),
        productosListEl: document.getElementById('myProductosList'),
        deudoresListEl: document.getElementById('myDeudoresList'),
        tbody: document.getElementById('myVentasTableBody'),
        filtroCliente: document.getElementById('myFiltroCliente'),
        clearClienteBtn: document.getElementById('btnClearMyFiltroCliente'),
        filtroEstado: document.getElementById('myFiltroEstado'),
        filtroEntrega: document.getElementById('myFiltroEntrega'),
        filtroLimit: document.getElementById('myFiltroLimit'),
        footerBadge: document.getElementById('userStatusFooter')
    };

    if (dom.filtroLimit) dom.filtroLimit.value = String(state.currentLimit);

    const editModal = createSaleEditModal({
        salesApi: api.sales,
        onSaved: () => loadVendorDashboard({ bypassCache: true })
    });

    const renderSummary = () => renderMySummary(state.dashboard?.resumen, dom.productosListEl, dom.deudoresListEl, state.editingDisabled);
    const renderSalesTable = () => renderMySalesTable(dom.tbody, state, dom.filtroEstado, dom.filtroEntrega);
    const updatePagination = () => updateMyPaginationUI(state);

    const loadVendorDashboard = ({ bypassCache = false } = {}) => fetchAndRenderVendorDashboard(
        dom, state, api, { renderSummary, renderSalesTable, updatePagination }, bypassCache
    );

    async function handleSwitchVendor(allowCancel = true) {
        if (state.vendedoresCatalog.length === 0) return;
        const chosen = await openVendorPickerModal({
            vendedores: state.vendedoresCatalog,
            currentVendorId: state.activeVendor?.id || null,
            allowCancel
        });
        if (!chosen) return;

        state.activeVendor = vendorSession.setSelectedVendor(chosen);
        state.currentPage = 1;
        renderActiveVendorBar(dom.vendorBarMount, state.activeVendor, () => handleSwitchVendor(true));
        await loadVendorDashboard({ bypassCache: true });
    }

    bindMySalesEvents(dom, state, storage, {
        openEdit: (saleId) => openMySaleEditor(saleId, state, api, editModal),
        updatePagination,
        loadDashboard: loadVendorDashboard,
        renderSalesTable
    });

    preventActiveNavReload();
    void bootstrapMySalesPage(dom, state, container, {
        onSwitchVendor: () => handleSwitchVendor(true),
        loadDashboard: loadVendorDashboard
    });

    return { state, loadVendorDashboard };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initMySalesPage());
}
