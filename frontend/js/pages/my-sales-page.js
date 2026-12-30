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

export function initMySalesPage(container = createAppContainer()) {
    const { api, storage, auth, vendorSession } = container;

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

    const vendorBarMount = document.getElementById('activeVendorBarMount');
    const productosListEl = document.getElementById('myProductosList');
    const deudoresListEl = document.getElementById('myDeudoresList');
    const tbody = document.getElementById('myVentasTableBody');
    const filtroCliente = document.getElementById('myFiltroCliente');
    const clearClienteBtn = document.getElementById('btnClearMyFiltroCliente');
    const filtroEstado = document.getElementById('myFiltroEstado');
    const filtroEntrega = document.getElementById('myFiltroEntrega');
    const filtroLimit = document.getElementById('myFiltroLimit');
    const footerBadge = document.getElementById('userStatusFooter');

    if (filtroLimit) {
        filtroLimit.value = String(state.currentLimit);
    }

    const editModal = createSaleEditModal({
        salesApi: api.sales,
        onSaved: () => loadVendorDashboard({ bypassCache: true })
    });

    function setText(id, val) {
        const node = document.getElementById(id);
        if (node) node.textContent = String(val);
    }

    function renderSummary() {
        const r = state.dashboard?.resumen;
        if (!r) return;

        setText('myTotalVentas', r.ventas_totales || 0);
        setText('myVentasCobradas', r.ventas_pagadas || 0);
        setText('myVentasPendientes', r.ventas_sin_pagar || 0);
        setText('myVentasEntregadas', r.ventas_entregadas || 0);
        setText('myTotalDelivery', r.total_delivery || 0);
        setText('myTotalRetiro', r.total_retiro || 0);

        setText('myMontoCobrado', formatCurrency(r.pagado || 0));
        setText('myTotalVendidoTag', `Total vendido: ${formatCurrency(r.total || 0)}`);
        setText('myCobradoEfectivo', formatCurrency(r.pagado_efectivo || 0));
        setText('myCobradoTransf', formatCurrency(r.pagado_transferencia || 0));

        setText('myMontoPendiente', formatCurrency(r.deuda || 0));
        setText('myPendienteEfectivo', formatCurrency(r.deuda_efectivo || 0));
        setText('myPendienteTransf', formatCurrency(r.deuda_transferencia || 0));

        // Products sold (Productos individuales + Ventas por ítem con barras proporcionales)
        if (productosListEl) {
            clearChildren(productosListEl);
            const prods = r.productos_vendidos || [];
            const desglose = r.productos_desglosados || [];
            const totalItemsVendidos = prods.reduce((sum, p) => sum + (p.cantidad || 0), 0);
            const totalUnidades = desglose.reduce((sum, p) => sum + (p.cantidad || 0), 0);

            const maxDesg = Math.max(1, ...desglose.map((p) => p.cantidad || 0));
            const individualCard = el('div', { className: 'resumen-list-card' }, [
                el('div', { className: 'resumen-list-header' }, [
                    el('span', {}, [icon('list_alt'), ' Productos Individuales']),
                    el('span', { className: 'resumen-list-badge', text: `${totalUnidades} u.` })
                ]),
                el('div', { className: 'resumen-list-body' }, desglose.length > 0
                    ? desglose.map((p) => {
                        const pct = Math.round(((p.cantidad || 0) / maxDesg) * 100);
                        return el('div', { className: 'resumen-prod-row' }, [
                            el('div', { className: 'resumen-prod-top' }, [
                                el('span', { className: 'resumen-prod-name', text: p.nombre }),
                                el('span', { className: 'resumen-prod-qty resumen-prod-qty-accent', text: `${p.cantidad} u.` })
                            ]),
                            el('div', { className: 'resumen-prod-bar' }, [
                                el('div', { className: 'resumen-prod-bar-fill resumen-prod-bar-accent', style: { width: `${pct}%` } })
                            ])
                        ]);
                    })
                    : [el('div', { className: 'resumen-list-empty', text: 'Sin productos individuales aún' })]
                )
            ]);

            const maxProd = Math.max(1, ...prods.map((p) => p.cantidad || 0));
            const ventasCard = el('div', { className: 'resumen-list-card' }, [
                el('div', { className: 'resumen-list-header' }, [
                    el('span', {}, [icon('inventory_2'), ' Ventas por Ítem (Incluye Combos)']),
                    el('span', { className: 'resumen-list-badge', text: `${totalItemsVendidos} ${totalItemsVendidos === 1 ? 'ítem' : 'ítems'}` })
                ]),
                el('div', { className: 'resumen-list-body' }, prods.length > 0
                    ? prods.map((p) => {
                        const pct = Math.round(((p.cantidad || 0) / maxProd) * 100);
                        return el('div', { className: 'resumen-prod-row' }, [
                            el('div', { className: 'resumen-prod-top' }, [
                                el('span', { className: 'resumen-prod-name', text: p.nombre }),
                                el('span', { className: 'resumen-prod-qty', text: String(p.cantidad) })
                            ]),
                            el('div', { className: 'resumen-prod-bar' }, [
                                el('div', { className: 'resumen-prod-bar-fill', style: { width: `${pct}%` } })
                            ])
                        ]);
                    })
                    : [el('div', { className: 'resumen-list-empty', text: 'Todavía no registraste ventas.' })]
                )
            ]);

            productosListEl.appendChild(individualCard);
            productosListEl.appendChild(ventasCard);
        }

        // Debtors list with quick edit action
        if (deudoresListEl) {
            clearChildren(deudoresListEl);
            const deudores = r.deudores || [];
            if (deudores.length === 0) {
                deudoresListEl.appendChild(
                    el('div', { className: 'vendedor-pagado-completo', style: { display: 'flex', alignItems: 'center', gap: '6px' } }, [
                        icon('check_circle', { color: '#16a34a' }),
                        '¡Excelente! No tenés ventas pendientes de cobro.'
                    ])
                );
            } else {
                const frag = document.createDocumentFragment();
                deudores.forEach((d) => {
                    const metodoLabel = d.payment_method === 'efectivo'
                        ? 'Efectivo'
                        : d.payment_method === 'transferencia'
                            ? 'Transferencia'
                            : d.payment_method || 'Otro';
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
                                    disabled: state.editingDisabled,
                                    dataset: { editSaleId: d.venta_id },
                                    text: 'Editar'
                                })
                            ])
                        ])
                    );
                });
                deudoresListEl.appendChild(frag);
            }
        }
    }

    function renderSalesTable() {
        if (!tbody) return;
        clearChildren(tbody);

        const estadoVal = filtroEstado?.value || '';
        const entregaVal = filtroEntrega?.value || '';

        const ventas = (state.dashboard?.ventas || []).filter((v) => {
            if (estadoVal && v.estado !== estadoVal) return false;
            if (entregaVal === 'delivery' && v.tipo_entrega !== 'delivery' && v.tipo_entrega !== 'envio') return false;
            if (entregaVal === 'retiro' && v.tipo_entrega !== 'retiro') return false;
            return true;
        });

        if (ventas.length === 0) {
            tbody.appendChild(
                el('tr', {}, [
                    el('td', { colspan: 9, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No tenés ventas para mostrar con estos filtros' })
                ])
            );
            return;
        }

        const frag = document.createDocumentFragment();
        ventas.forEach((v) => {
            const itemsSummary = Array.isArray(v.items) && v.items.length > 0
                ? v.items.map((it) => {
                    const p = state.productosCatalog.find((pr) => pr.id === it.product_id);
                    return `${it.cantidad}x ${p ? p.tipo_pizza : (it.tipo || `Producto #${it.product_id}`)}`;
                }).join(', ')
                : 'Sin items';

            const estadoClass = !v.estado || v.estado === 'sin_pagar' ? 'sin-pagar' : String(v.estado).replace('_', '-');
            const pagoIcon = v.payment_method === 'efectivo'
                ? icon('payments', null, 'Efectivo')
                : icon('account_balance', null, 'Transferencia');
            const entregaIcon = v.tipo_entrega === 'envio' || v.tipo_entrega === 'delivery'
                ? icon('local_shipping', null, 'Delivery')
                : icon('storefront', null, 'Retiro');

            frag.appendChild(
                el('tr', {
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
                            disabled: state.editingDisabled,
                            dataset: { editSaleId: v.id },
                            text: 'Editar'
                        })
                    ])
                ])
            );
        });
        tbody.appendChild(frag);
    }

    function updatePaginationUI() {
        setText('myCurrentPageDisplay', `Página ${state.currentPage}`);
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

    function applyEditingAvailability(cfg = {}, user = null) {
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

    async function openEditForSaleId(saleId) {
        if (state.editingDisabled) {
            showToast(state.closureMessage, 'warning');
            return;
        }
        let venta = (state.dashboard?.ventas || []).find((v) => v.id === saleId);
        if (!venta) {
            try {
                const resp = await api.sales.getById(saleId, {
                    vendedorId: state.activeVendor?.id || null
                });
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

    async function loadVendorDashboard({ bypassCache = false } = {}) {
        if (!state.activeVendor) return;
        if (state.abortController) state.abortController.abort();
        state.abortController = new AbortController();

        renderTableRowsSkeletons(tbody, Math.min(state.currentLimit, 6), 9);

        try {
            const clienteQuery = (filtroCliente?.value || '').trim();
            const resp = await api.sales.getByVendor({
                vendedorId: state.activeVendor.id,
                limit: state.currentLimit,
                page: state.currentPage,
                cliente: clienteQuery,
                bypassCache,
                signal: state.abortController.signal
            });
            state.dashboard = resp?.data || resp || null;
            renderSummary();
            renderSalesTable();
            updatePaginationUI();
        } catch (err) {
            if (err.name === 'AbortError') return;
            showToast(`Error cargando tus ventas: ${err.message}`, 'error');
        }
    }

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
        renderActiveVendorBar(vendorBarMount, state.activeVendor, () => handleSwitchVendor(true));
        await loadVendorDashboard({ bypassCache: true });
    }

    // Event delegation for Edit buttons (in both table and debtors list)
    tbody?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-edit-sale-id]');
        if (!btn) return;
        openEditForSaleId(parseInt(btn.dataset.editSaleId, 10));
    });

    deudoresListEl?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-edit-sale-id]');
        if (!btn) return;
        openEditForSaleId(parseInt(btn.dataset.editSaleId, 10));
    });

    const debouncedClienteSearch = debounce(() => {
        state.currentPage = 1;
        updatePaginationUI();
        loadVendorDashboard();
    }, 250);

    filtroCliente?.addEventListener('input', () => {
        clearClienteBtn?.classList.toggle('hidden', !filtroCliente.value.trim());
        debouncedClienteSearch();
    });
    clearClienteBtn?.addEventListener('click', () => {
        if (filtroCliente) {
            filtroCliente.value = '';
            filtroCliente.focus();
        }
        clearClienteBtn.classList.add('hidden');
        state.currentPage = 1;
        updatePaginationUI();
        loadVendorDashboard();
    });

    filtroEstado?.addEventListener('change', renderSalesTable);
    filtroEntrega?.addEventListener('change', renderSalesTable);

    document.getElementById('myBtnPrevPage')?.addEventListener('click', () => {
        if (state.currentPage > 1) {
            state.currentPage--;
            updatePaginationUI();
            loadVendorDashboard();
        }
    });
    document.getElementById('myBtnNextPage')?.addEventListener('click', () => {
        if ((state.dashboard?.ventas || []).length === state.currentLimit) {
            state.currentPage++;
            updatePaginationUI();
            loadVendorDashboard();
        }
    });
    filtroLimit?.addEventListener('change', (e) => {
        state.currentLimit = parseInt(e.target.value, 10) || 10;
        storage.setPreference(PREF_MY_LIMIT, state.currentLimit);
        state.currentPage = 1;
        updatePaginationUI();
        loadVendorDashboard();
    });

    async function bootstrap() {
        renderTableRowsSkeletons(tbody, 5, 9);
        try {
            const [vendorsResp, productsResp, configResp, currentUser] = await Promise.all([
                api.vendors.list(),
                api.products.list(),
                api.data.getConfig({ bypassCache: true }).catch(() => null),
                footerBadge ? auth.syncFooterStatus(footerBadge) : auth.fetchCurrentUser()
            ]);
            state.vendedoresCatalog = Array.isArray(vendorsResp) ? vendorsResp : (vendorsResp?.data || []);
            state.productosCatalog = Array.isArray(productsResp) ? productsResp : (productsResp?.data || []);
            applyEditingAvailability(configResp?.data || configResp || {}, currentUser);

            state.activeVendor = vendorSession.resolveAgainstCatalog(state.vendedoresCatalog);
            if (!state.activeVendor && state.vendedoresCatalog.length > 0) {
                const chosen = await openVendorPickerModal({
                    vendedores: state.vendedoresCatalog,
                    allowCancel: false
                });
                state.activeVendor = vendorSession.setSelectedVendor(chosen);
            }

            renderActiveVendorBar(vendorBarMount, state.activeVendor, () => handleSwitchVendor(true));
            await loadVendorDashboard();
        } catch (err) {
            showToast(`Error inicializando Mis Ventas: ${err.message}`, 'error');
        }
    }

    preventActiveNavReload();
    bootstrap();

    return { state, loadVendorDashboard };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initMySalesPage());
}
