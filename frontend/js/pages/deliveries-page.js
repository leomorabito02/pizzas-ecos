import { createAppContainer } from '../core/container.js';
import { AuthService } from '../core/auth-service.js';
import {
    clearChildren,
    el,
    formatCurrency,
    formatEstado,
    icon,
    parseArgentinoFloat,
    preventActiveNavReload,
    renderClosureBanner
} from '../core/dom.js';
import { showToast } from '../ui/feedback.js';
import { renderVendorCardsSkeletons } from '../ui/skeletons.js';

function normalizeText(value) {
    return String(value || '')
        .toLowerCase()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .trim();
}

export function initDeliveriesPage(container = createAppContainer()) {
    const { api, auth } = container;

    const state = {
        allSales: [],
        productosCatalog: [],
        searchTerm: '',
        estadoFilter: 'pendientes',
        tipoEntregaFilter: '',
        busySaleIds: new Set(),
        abortController: null,
        editingDisabled: false,
        closureMessage: 'La edición de ventas y entregas se encuentra temporalmente deshabilitada.'
    };

    const searchInput = document.getElementById('deliverySearchInput');
    const clearSearchBtn = document.getElementById('btnClearDeliverySearch');
    const statusTabs = document.getElementById('deliveryStatusTabs');
    const typeChips = document.getElementById('deliveryTypeChips');
    const refreshBtn = document.getElementById('btnRefreshDeliveries');
    const resultsMeta = document.getElementById('deliveriesResultsMeta');
    const listEl = document.getElementById('deliveriesList');
    const footerBadge = document.getElementById('userStatusFooter');

    function setText(id, val) {
        const node = document.getElementById(id);
        if (node) node.textContent = String(val);
    }

    function updateSummaryCounters() {
        let pendientes = 0;
        let sinPagar = 0;
        let pagadas = 0;
        let entregadas = 0;

        state.allSales.forEach((v) => {
            if (v.estado === 'entregada') {
                entregadas++;
            } else if (v.estado === 'pagada') {
                pagadas++;
                pendientes++;
            } else {
                sinPagar++;
                pendientes++;
            }
        });

        setText('countPendientes', pendientes);
        setText('countSinPagar', sinPagar);
        setText('countPagadas', pagadas);
        setText('countEntregadas', entregadas);
        setText('countTodas', state.allSales.length);
    }

    function getFilteredSales() {
        const normQ = normalizeText(state.searchTerm);
        const cleanQ = normQ.replace(/^#/, '');

        return state.allSales.filter((v) => {
            // Status filter
            if (state.estadoFilter === 'pendientes' && v.estado === 'entregada') return false;
            if (state.estadoFilter === 'sin_pagar' && v.estado && v.estado !== 'sin_pagar') return false;
            if (state.estadoFilter === 'pagada' && v.estado !== 'pagada') return false;
            if (state.estadoFilter === 'entregada' && v.estado !== 'entregada') return false;

            // Delivery type filter
            if (state.tipoEntregaFilter === 'retiro' && v.tipo_entrega !== 'retiro') return false;
            if (
                state.tipoEntregaFilter === 'delivery' &&
                v.tipo_entrega !== 'delivery' &&
                v.tipo_entrega !== 'envio' &&
                Boolean(v.tipo_entrega)
            ) {
                return false;
            }

            // Instant search by customer, vendor, phone, or #ID
            if (normQ) {
                const matchCliente = normalizeText(v.cliente).includes(normQ);
                const matchVendedor = normalizeText(v.vendedor).includes(normQ);
                const matchTel = v.telefono_cliente ? String(v.telefono_cliente).includes(cleanQ) : false;
                const matchId = String(v.id) === cleanQ;
                if (!matchCliente && !matchVendedor && !matchTel && !matchId) return false;
            }

            return true;
        });
    }

    function formatItemLabel(it) {
        const found = state.productosCatalog.find((p) => p.id === it.product_id);
        return found ? found.tipo_pizza : (it.tipo || `Producto #${it.product_id}`);
    }

    function buildActionBar(sale) {
        const isBusy = state.busySaleIds.has(sale.id);
        const isDisabled = isBusy || state.editingDisabled;
        const estado = sale.estado || 'sin_pagar';

        if (estado === 'entregada') {
            return el('div', { className: 'delivery-card-actions delivery-card-done-bar' }, [
                el('span', { className: 'delivery-done-label' }, [
                    icon('verified', { fontSize: '18px' }),
                    ' Pedido entregado'
                ]),
                el('button', {
                    type: 'button',
                    className: 'btn-delivery-undo',
                    disabled: isDisabled,
                    dataset: { deliveryAction: 'pagada', saleId: sale.id },
                    text: 'Deshacer'
                })
            ]);
        }

        if (estado === 'pagada') {
            return el('div', { className: 'delivery-card-actions' }, [
                el('button', {
                    type: 'button',
                    className: 'btn-delivery-action btn-delivery-deliver',
                    disabled: isDisabled,
                    dataset: { deliveryAction: 'entregada', saleId: sale.id }
                }, [
                    icon('check_circle', { fontSize: '20px' }),
                    isBusy ? ' Guardando...' : ' Marcar Entregada'
                ])
            ]);
        }

        // sin_pagar: allow ANY vendor to mark as paid OR collect + deliver in 1 tap
        return el('div', { className: 'delivery-card-actions delivery-actions-dual' }, [
            el('button', {
                type: 'button',
                className: 'btn-delivery-action btn-delivery-pay',
                disabled: isDisabled,
                dataset: { deliveryAction: 'pagada', saleId: sale.id }
            }, [
                icon('payments', { fontSize: '19px' }),
                isBusy ? ' Guardando...' : ' Marcar Pagada'
            ]),
            el('button', {
                type: 'button',
                className: 'btn-delivery-action btn-delivery-deliver',
                disabled: isDisabled,
                dataset: { deliveryAction: 'entregada', saleId: sale.id }
            }, [
                icon('local_shipping', { fontSize: '19px' }),
                ' Cobrar y Entregar'
            ])
        ]);
    }

    function renderDeliveries() {
        if (!listEl) return;
        clearChildren(listEl);

        const filtered = getFilteredSales();
        if (resultsMeta) {
            const label = filtered.length === 1 ? '1 pedido' : `${filtered.length} pedidos`;
            resultsMeta.textContent = state.searchTerm
                ? `Mostrando ${label} para "${state.searchTerm.trim()}"`
                : `Mostrando ${label}`;
        }

        if (filtered.length === 0) {
            listEl.appendChild(
                el('div', { className: 'deliveries-empty' }, [
                    icon('inventory_2', { fontSize: '40px', opacity: '0.4' }),
                    el('p', {
                        text: state.searchTerm
                            ? 'No se encontraron pedidos con ese cliente o vendedor.'
                            : 'No hay pedidos en esta categoría.'
                    })
                ])
            );
            return;
        }

        const frag = document.createDocumentFragment();
        filtered.forEach((v) => {
            const estado = v.estado || 'sin_pagar';
            const estadoClass = estado.replace('_', '-');
            const isRetiro = v.tipo_entrega === 'retiro';
            const isEfectivo = v.payment_method === 'efectivo';
            const items = Array.isArray(v.items) ? v.items : [];

            frag.appendChild(
                el('article', { className: `delivery-card delivery-card-${estadoClass}` }, [
                    el('div', { className: 'delivery-card-top' }, [
                        el('div', { className: 'delivery-customer-block' }, [
                            el('div', { className: 'delivery-customer-name' }, [
                                el('strong', { text: v.cliente || 'Sin cliente' }),
                                el('span', { className: 'delivery-sale-id', text: `#${v.id}` })
                            ]),
                            el('div', { className: 'delivery-vendor-line' }, [
                                icon('person', { fontSize: '15px' }),
                                el('span', { text: `Vendedor: ${v.vendedor || '-'}` })
                            ])
                        ]),
                        el('span', { className: `estado-badge ${estadoClass}`, text: formatEstado(estado) })
                    ]),
                    el('div', { className: 'delivery-items-list' }, items.length > 0
                        ? items.map((it) => el('span', {
                            className: 'delivery-item-pill',
                            text: `${it.cantidad}× ${formatItemLabel(it)}`
                        }))
                        : [el('span', { className: 'delivery-item-pill', text: 'Sin productos' })]
                    ),
                    el('div', { className: 'delivery-meta-strip' }, [
                        el('span', { className: 'delivery-meta-chip' }, [
                            icon(isRetiro ? 'storefront' : 'local_shipping', { fontSize: '16px' }),
                            isRetiro ? ' Retiro' : ' Delivery'
                        ]),
                        el('span', { className: 'delivery-meta-chip' }, [
                            icon(isEfectivo ? 'payments' : 'account_balance', { fontSize: '16px' }),
                            isEfectivo ? ' Efectivo' : ' Transferencia'
                        ]),
                        el('strong', { className: 'delivery-card-total', text: formatCurrency(parseArgentinoFloat(v.total)) })
                    ]),
                    buildActionBar(v)
                ])
            );
        });

        listEl.appendChild(frag);
    }

    function applyEditingAvailability(cfg = {}, user = null) {
        const enabled = cfg.edicion_ventas_habilitada !== false;
        const isAdmin = Boolean(user && AuthService.isAdminRole(user.rol));
        const customMsg = (cfg.mensaje_cierre || '').trim();
        state.closureMessage = customMsg || 'La edición de ventas y entregas se encuentra temporalmente deshabilitada.';
        state.editingDisabled = !enabled && !isAdmin;

        const anchor = document.querySelector('.deliveries-toolbar') || listEl;
        if (!enabled) {
            renderClosureBanner(anchor, {
                visible: true,
                isAdminBypass: isAdmin,
                title: isAdmin
                    ? 'Cobros y entregas pausados para vendedores'
                    : 'Cobros y entregas temporalmente pausados',
                message: isAdmin
                    ? 'Podés seguir marcando pagos y entregas porque tenés una sesión de administrador activa.'
                    : state.closureMessage
            });
        } else {
            renderClosureBanner(anchor, { visible: false });
        }
    }

    async function handleQuickStatusUpdate(saleId, nextEstado) {
        if (state.editingDisabled) {
            showToast(state.closureMessage, 'warning');
            return;
        }
        const sale = state.allSales.find((v) => v.id === saleId);
        if (!sale || state.busySaleIds.has(saleId)) return;

        state.busySaleIds.add(saleId);
        renderDeliveries();

        try {
            // Omit vendedor_id intentionally so any vendor can mark another vendor's sale as paid or delivered.
            await api.sales.update(saleId, {
                ...(sale.version ? { version: sale.version } : {}),
                estado: nextEstado,
                payment_method: sale.payment_method || 'efectivo',
                tipo_entrega: sale.tipo_entrega === 'delivery' ? 'envio' : (sale.tipo_entrega || 'envio')
            });
            sale.estado = nextEstado;
            sale.version = (sale.version || 1) + 1;
            updateSummaryCounters();
            const label = nextEstado === 'entregada'
                ? `Pedido #${saleId} marcado como Entregado`
                : `Pedido #${saleId} marcado como Pagado`;
            showToast(label, 'success');
        } catch (err) {
            if (err.status === 409) {
                showToast(`El pedido #${saleId} fue modificado por otra persona. Actualizando lista...`, 'warning');
                await loadDeliveries({ bypassCache: true });
            } else if (err.status === 403) {
                applyEditingAvailability({ edicion_ventas_habilitada: false, mensaje_cierre: err.message }, null);
                showToast(err.message || state.closureMessage, 'warning');
            } else {
                showToast(`Error al actualizar pedido #${saleId}: ${err.message}`, 'error');
            }
        } finally {
            state.busySaleIds.delete(saleId);
            renderDeliveries();
        }
    }

    async function loadDeliveries({ bypassCache = false } = {}) {
        if (state.abortController) state.abortController.abort();
        state.abortController = new AbortController();
        const { signal } = state.abortController;

        renderVendorCardsSkeletons(listEl, 4);

        try {
            const [prodResp, delivResp, cfgResp, currentUser] = await Promise.all([
                api.products.list({ bypassCache, signal }),
                api.sales.listDeliveries({ bypassCache, signal }),
                api.data.getConfig({ bypassCache: true, signal }).catch(() => null),
                footerBadge ? auth.syncFooterStatus(footerBadge) : auth.fetchCurrentUser()
            ]);
            const productos = Array.isArray(prodResp) ? prodResp : (prodResp?.data || []);
            const payload = delivResp?.data || delivResp || {};

            applyEditingAvailability(cfgResp?.data || cfgResp || {}, currentUser);
            state.productosCatalog = productos;
            state.allSales = Array.isArray(payload.ventas) ? payload.ventas : [];
            updateSummaryCounters();
            renderDeliveries();
        } catch (err) {
            if (err.name === 'AbortError') return;
            showToast(`Error al cargar entregas: ${err.message}`, 'error');
            if (listEl) {
                clearChildren(listEl);
                listEl.appendChild(el('div', { className: 'deliveries-empty', text: 'No se pudieron cargar las entregas.' }));
            }
        }
    }

    // Search & filter bindings
    searchInput?.addEventListener('input', () => {
        state.searchTerm = searchInput.value;
        clearSearchBtn?.classList.toggle('hidden', !state.searchTerm);
        renderDeliveries();
    });

    clearSearchBtn?.addEventListener('click', () => {
        if (searchInput) {
            searchInput.value = '';
            searchInput.focus();
        }
        state.searchTerm = '';
        clearSearchBtn.classList.add('hidden');
        renderDeliveries();
    });

    statusTabs?.addEventListener('click', (e) => {
        const pill = e.target.closest('.delivery-status-pill');
        if (!pill) return;
        state.estadoFilter = pill.dataset.estado || 'pendientes';
        statusTabs.querySelectorAll('.delivery-status-pill').forEach((p) => {
            p.classList.toggle('active', p === pill);
        });
        renderDeliveries();
    });

    typeChips?.addEventListener('click', (e) => {
        const chip = e.target.closest('.delivery-type-chip');
        if (!chip) return;
        state.tipoEntregaFilter = chip.dataset.tipo || '';
        typeChips.querySelectorAll('.delivery-type-chip').forEach((c) => {
            c.classList.toggle('active', c === chip);
        });
        renderDeliveries();
    });

    refreshBtn?.addEventListener('click', () => loadDeliveries({ bypassCache: true }));

    listEl?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-delivery-action]');
        if (!btn) return;
        const saleId = parseInt(btn.dataset.saleId, 10);
        const nextEstado = btn.dataset.deliveryAction;
        if (saleId > 0 && nextEstado) {
            handleQuickStatusUpdate(saleId, nextEstado);
        }
    });

    preventActiveNavReload();
    loadDeliveries();

    return { state, loadDeliveries };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initDeliveriesPage());
}
