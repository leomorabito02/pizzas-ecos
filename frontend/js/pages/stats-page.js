import { createAppContainer } from '../core/container.js';
import {
    clearChildren,
    debounce,
    el,
    formatCurrency,
    formatEstado,
    icon,
    parseArgentinoFloat,
    preventActiveNavReload
} from '../core/dom.js';
import { showToast } from '../ui/feedback.js';
import {
    renderStatCardsSkeletons,
    renderTableRowsSkeletons,
    renderVendorCardsSkeletons
} from '../ui/skeletons.js';

const PREF_PAGE_LIMIT = 'statsPageLimit';

/**
 * General Statistics Page (Read-Only overview of all vendors & sales).
 * Editing is scoped exclusively to mis-ventas.html per vendor.
 */
export function initStatsPage(container = createAppContainer()) {
    const { api, storage, auth } = container;

    const state = {
        datosVentas: { resumen: null, vendedores: [], ventas: [] },
        productosCache: [],
        currentPage: 1,
        currentLimit: storage.getPreference(PREF_PAGE_LIMIT, 10) || 10,
        filtersInitialized: false,
        salesAbortController: null,
        donations: [],
        donationsPage: 1,
        donationsLimit: 20,
        donationsLoaded: false,
        donationsAbortController: null
    };

    const productosCounters = document.getElementById('productosCounters');
    const desgloseCounters = document.getElementById('productosDesglosadosCounters');
    const vendedoresDetail = document.getElementById('vendedoresDetail');
    const ventasTbody = document.getElementById('ventasTableBody');
    const donacionesTbody = document.getElementById('donacionesTableBody');
    const filtroCliente = document.getElementById('filtroCliente');
    const clearClienteBtn = document.getElementById('btnClearFiltroCliente');
    const filtroVendedor = document.getElementById('filtroVendedor');
    const filtroEntrega = document.getElementById('filtroEntrega');
    const filtroPago = document.getElementById('filtroPago');
    const filtroLimit = document.getElementById('filtroLimitVentas');
    const ordenarVendedores = document.getElementById('ordenarVendedores');
    const filtroVendEsp = document.getElementById('filtroVendedorEspecifico');
    const optgroupVendedores = document.getElementById('optgroupVendedores');
    const footerUserBadge = document.getElementById('userStatusFooter');

    if (filtroLimit) {
        filtroLimit.value = String(state.currentLimit);
    }

    function setText(id, value) {
        const node = document.getElementById(id);
        if (node) node.textContent = String(value);
    }

    function renderProductosCounters() {
        const resumen = state.datosVentas.resumen;
        if (!resumen) return;

        const vendidos = resumen.productos_vendidos || [];
        const desglosados = resumen.productos_desglosados || [];

        const totalVendidos = vendidos.reduce((sum, p) => sum + (p.cantidad || 0), 0);
        const totalDesglosados = desglosados.reduce((sum, p) => sum + (p.cantidad || 0), 0);
        setText('totalItemsVendidos', `${totalVendidos} ${totalVendidos === 1 ? 'ítem' : 'ítems'}`);
        setText('totalUnidadesDesglose', `${totalDesglosados} u.`);

        if (productosCounters) {
            clearChildren(productosCounters);
            if (vendidos.length === 0) {
                productosCounters.appendChild(el('div', { className: 'resumen-list-empty', text: 'Sin ítems vendidos aún' }));
            } else {
                const maxQty = Math.max(1, ...vendidos.map((p) => p.cantidad || 0));
                const frag = document.createDocumentFragment();
                vendidos.forEach((prod) => {
                    const pct = Math.round(((prod.cantidad || 0) / maxQty) * 100);
                    frag.appendChild(
                        el('div', { className: 'resumen-prod-row' }, [
                            el('div', { className: 'resumen-prod-top' }, [
                                el('div', { className: 'resumen-prod-info' }, [
                                    el('span', { className: 'resumen-prod-name', text: prod.nombre }),
                                    el('small', { className: 'resumen-prod-meta', text: `${formatCurrency(prod.precio || 0)} c/u` })
                                ]),
                                el('span', { className: 'resumen-prod-qty', text: String(prod.cantidad) })
                            ]),
                            el('div', { className: 'resumen-prod-bar' }, [
                                el('div', { className: 'resumen-prod-bar-fill', style: { width: `${pct}%` } })
                            ])
                        ])
                    );
                });
                productosCounters.appendChild(frag);
            }
        }

        if (desgloseCounters) {
            clearChildren(desgloseCounters);
            if (desglosados.length === 0) {
                desgloseCounters.appendChild(el('div', { className: 'resumen-list-empty', text: 'Sin productos individuales aún' }));
            } else {
                const maxQty = Math.max(1, ...desglosados.map((p) => p.cantidad || 0));
                const frag = document.createDocumentFragment();
                desglosados.forEach((prod) => {
                    const pct = Math.round(((prod.cantidad || 0) / maxQty) * 100);
                    frag.appendChild(
                        el('div', { className: 'resumen-prod-row' }, [
                            el('div', { className: 'resumen-prod-top' }, [
                                el('span', { className: 'resumen-prod-name', text: prod.nombre }),
                                el('span', { className: 'resumen-prod-qty resumen-prod-qty-accent', text: `${prod.cantidad} u.` })
                            ]),
                            el('div', { className: 'resumen-prod-bar' }, [
                                el('div', { className: 'resumen-prod-bar-fill resumen-prod-bar-accent', style: { width: `${pct}%` } })
                            ])
                        ])
                    );
                });
                desgloseCounters.appendChild(frag);
            }
        }
    }

    function renderResumen() {
        const r = state.datosVentas.resumen;
        if (!r) return;
        renderProductosCounters();

        setText('totalDelivery', Math.round(r.total_delivery || 0));
        setText('totalRetiro', Math.round(r.total_retiro || 0));
        setText('pendienteCobro', formatCurrency(r.pendiente_cobro || 0));
        setText('efectivoCobrado', formatCurrency(r.efectivo_cobrado || 0));
        setText('transferenciaCobrada', formatCurrency(r.transferencia_cobrada || 0));
        setText('donacionesEfectivo', formatCurrency(r.donaciones_efectivo || 0));
        setText('donacionesTransferencia', formatCurrency(r.donaciones_transferencia || 0));
        setText('totalCobrado', formatCurrency(r.total_cobrado || 0));
        setText('ventasSinPagar', Math.round(r.ventas_sin_pagar || 0));
        setText('ventasPagadas', Math.round(r.ventas_pagadas || 0));
        setText('ventasEntregadas', Math.round(r.ventas_entregadas || 0));
        setText('totalVentas', Math.round(r.ventas_totales || 0));
    }

    function buildDesgloseBlock(extraClass, titleIcon, title, total, efectivo, transferencia) {
        return el('div', { className: `vendedor-desglose ${extraClass}` }, [
            el('div', { className: 'desglose-header' }, [
                el('span', { className: 'desglose-title' }, [
                    icon(titleIcon, { fontSize: '16px', verticalAlign: 'middle', marginRight: '4px' }),
                    ` ${title}`
                ]),
                el('span', { className: 'desglose-total', text: `$${total.toFixed(2)}` })
            ]),
            el('div', { className: 'desglose-items' }, [
                el('div', { className: 'desglose-item' }, [
                    el('span', {}, [icon('payments', { fontSize: '16px', verticalAlign: 'middle', marginRight: '4px' }), ' Efectivo:']),
                    el('strong', { text: `$${efectivo.toFixed(2)}` })
                ]),
                el('div', { className: 'desglose-item' }, [
                    el('span', {}, [icon('account_balance', { fontSize: '16px', verticalAlign: 'middle', marginRight: '4px' }), ' Transferencia:']),
                    el('strong', { text: `$${transferencia.toFixed(2)}` })
                ])
            ])
        ]);
    }

    function renderVendedores() {
        if (!vendedoresDetail) return;
        clearChildren(vendedoresDetail);

        const vendedores = state.datosVentas.vendedores || [];
        if (vendedores.length === 0) {
            vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: 'No se encontraron vendedores' }));
            return;
        }

        const orderBy = ordenarVendedores?.value || 'ventas-desc';
        const nombreFilter = filtroVendEsp?.value || '';

        const filtrados = vendedores
            .filter((v) => !nombreFilter || v.nombre === nombreFilter)
            .sort((a, b) => {
                if (orderBy === 'ventas-asc') {
                    return (a.cantidad || 0) - (b.cantidad || 0) || a.nombre.localeCompare(b.nombre, 'es');
                }
                if (orderBy === 'nombre-asc') {
                    return a.nombre.localeCompare(b.nombre, 'es');
                }
                if (orderBy === 'nombre-desc') {
                    return b.nombre.localeCompare(a.nombre, 'es');
                }
                return (b.cantidad || 0) - (a.cantidad || 0) || a.nombre.localeCompare(b.nombre, 'es');
            });

        if (filtrados.length === 0) {
            const msg = nombreFilter
                ? `No se encontró el vendedor "${nombreFilter}"`
                : 'No hay vendedores';
            vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: msg }));
            return;
        }

        const frag = document.createDocumentFragment();
        filtrados.forEach((v) => {
            const cantidad = Math.round(v.cantidad || 0);
            const prods = v.productos_vendidos || [];
            const desglose = v.productos_desglosados || [];
            const totalItemsVendidos = prods.reduce((sum, p) => sum + (p.cantidad || 0), 0);
            const totalUnidades = desglose.reduce((sum, p) => sum + (p.cantidad || 0), 0);
            const deudores = v.deudores || [];

            const ventasSection = el('div', { className: 'vendedor-section' }, [
                el('div', { className: 'vendedor-section-header' }, [
                    el('span', { className: 'vendedor-section-title' }, [
                        icon('inventory_2', { fontSize: '16px' }),
                        ' Ventas'
                    ]),
                    el('span', { className: 'vendedor-section-badge', text: `${totalItemsVendidos} ítems` })
                ]),
                prods.length > 0
                    ? el('div', { className: 'vendedor-product-list' }, prods.map((p) => el('div', { className: 'vendedor-product-row' }, [
                        el('span', { className: 'vendedor-product-name', text: p.nombre }),
                        el('span', { className: 'vendedor-product-qty', text: String(p.cantidad) })
                    ])))
                    : el('div', { className: 'vendedor-empty-note', text: 'Sin ventas registradas' })
            ]);

            const individualSection = desglose.length > 0
                ? el('div', { className: 'vendedor-section' }, [
                    el('div', { className: 'vendedor-section-header' }, [
                        el('span', { className: 'vendedor-section-title' }, [
                            icon('shopping_bag', { fontSize: '16px' }),
                            ' Productos individuales'
                        ]),
                        el('span', { className: 'vendedor-section-badge', text: `${totalUnidades} u.` })
                    ]),
                    el('div', { className: 'vendedor-product-list' }, desglose.map((p) => el('div', { className: 'vendedor-product-row' }, [
                        el('span', { className: 'vendedor-product-name', text: p.nombre }),
                        el('span', { className: 'vendedor-product-qty', text: String(p.cantidad) })
                    ])))
                ])
                : null;

            const deudoresSection = deudores.length > 0
                ? el('details', { className: 'vendedor-deudores' }, [
                    el('summary', { className: 'vendedor-deudores-summary' }, [
                        icon('warning', { fontSize: '18px', color: 'var(--md-sys-color-error)' }),
                        el('span', { text: `Clientes que no pagaron (${deudores.length})` })
                    ]),
                    el('div', { className: 'deudores-list' }, deudores.map((d) => {
                        const isEf = d.payment_method === 'efectivo';
                        const isTr = d.payment_method === 'transferencia';
                        const methodIcon = isEf ? 'payments' : isTr ? 'account_balance' : 'help_outline';
                        const methodLabel = isEf ? 'Efectivo' : isTr ? 'Transferencia' : 'Otro';
                        return el('div', { className: 'deuda-item-mobile' }, [
                            el('div', { className: 'deuda-info' }, [
                                el('strong', { text: d.cliente || 'Sin cliente' }),
                                el('span', { className: 'deuda-metodo', style: { display: 'flex', alignItems: 'center', gap: '4px' } }, [
                                    icon(methodIcon, { fontSize: '15px' }),
                                    ` ${methodLabel}`
                                ])
                            ]),
                            el('div', { className: 'deuda-monto', text: `$${parseArgentinoFloat(d.total).toFixed(2)}` })
                        ]);
                    }))
                ])
                : el('div', { className: 'vendedor-pagado-completo' }, [
                    icon('check_circle', { fontSize: '18px', color: '#2e7d32' }),
                    ' Todos los clientes pagaron'
                ]);

            const cardChildren = [
                el('div', { className: 'vendedor-card-header' }, [
                    el('h3', { className: 'vendedor-card-title' }, [
                        icon('person'),
                        ` ${v.nombre}`
                    ]),
                    el('div', { className: 'vendedor-sales-pill' }, [
                        icon('receipt_long', { fontSize: '16px' }),
                        `${cantidad} ${cantidad === 1 ? 'Venta' : 'Ventas'}`
                    ])
                ]),
                ventasSection
            ];

            if (individualSection) {
                cardChildren.push(individualSection);
            }

            cardChildren.push(
                el('div', { className: 'vendedor-finance-group' }, [
                    buildDesgloseBlock('vendedor-desglose-pago', 'check_circle', 'Cobrado', v.pagado || 0, v.pagado_efectivo || 0, v.pagado_transferencia || 0),
                    buildDesgloseBlock('vendedor-desglose-deuda', 'schedule', 'Pendiente', v.deuda || 0, v.deuda_efectivo || 0, v.deuda_transferencia || 0),
                    el('div', { className: 'vendedor-total' }, [
                        el('span', { className: 'vendedor-total-label' }, [
                            icon('monetization_on', { fontSize: '18px' }),
                            ' Total vendedor'
                        ]),
                        el('span', { className: 'vendedor-total-value', text: `$${(v.total || 0).toFixed(2)}` })
                    ])
                ]),
                deudoresSection
            );

            frag.appendChild(el('div', { className: 'vendedor-card' }, cardChildren));
        });
        vendedoresDetail.appendChild(frag);
    }

    function renderVentas() {
        if (!ventasTbody) return;
        clearChildren(ventasTbody);

        const vendVal = filtroVendedor?.value || '';
        const entVal = filtroEntrega?.value || '';
        const pagoVal = filtroPago?.value || '';

        const filtradas = (state.datosVentas.ventas || []).filter((v) => {
            if (vendVal && v.vendedor !== vendVal) return false;
            if (entVal === 'delivery' && v.tipo_entrega !== 'delivery' && v.tipo_entrega !== 'envio') return false;
            if (entVal === 'retiro' && v.tipo_entrega !== 'retiro') return false;
            if (pagoVal === 'sin-pagar' && v.estado !== 'sin_pagar' && v.estado !== undefined) return false;
            if (pagoVal === 'pagada' && v.estado !== 'pagada') return false;
            if (pagoVal === 'entregada' && v.estado !== 'entregada') return false;
            return true;
        });

        if (filtradas.length === 0) {
            ventasTbody.appendChild(
                el('tr', {}, [
                    el('td', { colspan: 9, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No se encontraron ventas' })
                ])
            );
            return;
        }

        const frag = document.createDocumentFragment();
        filtradas.forEach((v) => {
            const itemsSummary = Array.isArray(v.items) && v.items.length > 0
                ? v.items.map((it) => {
                    const p = state.productosCache.find((pr) => pr.id === it.product_id);
                    const label = p ? p.tipo_pizza : (it.tipo || `Producto #${it.product_id}`);
                    return `${it.cantidad}x ${label}`;
                }).join(', ')
                : 'Sin items';

            const estadoClass = !v.estado || v.estado === 'sin_pagar' || v.estado === 'sin pagar'
                ? 'sin-pagar'
                : String(v.estado).replace('_', '-');

            const pagoIcon = v.payment_method === 'efectivo'
                ? icon('payments', null, 'Efectivo')
                : icon('account_balance', null, 'Transferencia');

            const entregaIcon = v.tipo_entrega === 'envio' || v.tipo_entrega === 'delivery'
                ? icon('local_shipping', null, 'Delivery')
                : icon('storefront', null, 'Retiro');

            frag.appendChild(
                el('tr', {}, [
                    el('td', { text: String(v.id) }),
                    el('td', { text: v.vendedor || '' }),
                    el('td', { text: v.cliente || '' }),
                    el('td', { text: v.telefono_cliente ? String(v.telefono_cliente) : '-' }),
                    el('td', { style: { fontSize: '12px' }, text: itemsSummary }),
                    el('td', {}, [el('strong', { text: `$${parseArgentinoFloat(v.total).toFixed(2)}` })]),
                    el('td', {}, [el('span', { className: `estado-badge ${estadoClass}`, text: formatEstado(v.estado) })]),
                    el('td', {}, [pagoIcon]),
                    el('td', {}, [entregaIcon])
                ])
            );
        });
        ventasTbody.appendChild(frag);
    }

    function updatePaginationUI() {
        setText('currentPageDisplay', `Página ${state.currentPage}`);
        const prev = document.getElementById('btnPrevPage');
        const next = document.getElementById('btnNextPage');
        if (prev) {
            prev.disabled = state.currentPage <= 1;
            prev.classList.toggle('disabled', state.currentPage <= 1);
        }
        if (next) {
            const hasLess = (state.datosVentas.ventas || []).length < state.currentLimit;
            next.disabled = hasLess;
            next.classList.toggle('disabled', hasLess);
        }
    }

    function updateOptgroupVendedores() {
        if (!optgroupVendedores) return;
        clearChildren(optgroupVendedores);
        const list = [...(state.datosVentas.vendedores || [])].sort((a, b) => a.nombre.localeCompare(b.nombre, 'es'));

        const frag = document.createDocumentFragment();
        list.forEach((v) => {
            const count = v.cantidad || 0;
            frag.appendChild(el('option', {
                value: v.nombre,
                text: `${v.nombre} (${count} ${count === 1 ? 'venta' : 'ventas'})`
            }));
        });
        optgroupVendedores.appendChild(frag);
    }

    function populateFilterOptions() {
        if (filtroVendedor && state.datosVentas.vendedores) {
            while (filtroVendedor.options.length > 1) filtroVendedor.remove(1);
            const names = state.datosVentas.vendedores
                .filter((v) => (v.cantidad || 0) > 0)
                .map((v) => v.nombre)
                .sort();
            const frag = document.createDocumentFragment();
            names.forEach((n) => frag.appendChild(el('option', { value: n, text: n })));
            filtroVendedor.appendChild(frag);
        }
        updateOptgroupVendedores();
    }

    function bindFilterListenersOnce() {
        if (state.filtersInitialized) return;
        state.filtersInitialized = true;

        const debouncedClienteSearch = debounce(() => {
            state.currentPage = 1;
            updatePaginationUI();
            loadData({ reloadGeneralStats: false });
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
            loadData({ reloadGeneralStats: false });
        });

        filtroVendedor?.addEventListener('change', () => {
            state.currentPage = 1;
            loadData({ reloadGeneralStats: false });
        });
        filtroEntrega?.addEventListener('change', renderVentas);
        filtroPago?.addEventListener('change', renderVentas);

        ordenarVendedores?.addEventListener('change', renderVendedores);
        filtroVendEsp?.addEventListener('change', renderVendedores);

        document.getElementById('btnPrevPage')?.addEventListener('click', () => {
            if (state.currentPage > 1) {
                state.currentPage--;
                updatePaginationUI();
                loadData({ reloadGeneralStats: false });
            }
        });
        document.getElementById('btnNextPage')?.addEventListener('click', () => {
            if ((state.datosVentas.ventas || []).length === state.currentLimit) {
                state.currentPage++;
                updatePaginationUI();
                loadData({ reloadGeneralStats: false });
            }
        });
        filtroLimit?.addEventListener('change', (e) => {
            state.currentLimit = parseInt(e.target.value, 10) || 10;
            storage.setPreference(PREF_PAGE_LIMIT, state.currentLimit);
            state.currentPage = 1;
            updatePaginationUI();
            loadData({ reloadGeneralStats: false });
        });
    }

    async function loadData({ reloadGeneralStats = true, bypassCache = false } = {}) {
        if (state.salesAbortController) {
            state.salesAbortController.abort();
        }
        state.salesAbortController = new AbortController();
        const { signal } = state.salesAbortController;

        if (reloadGeneralStats) {
            renderStatCardsSkeletons(productosCounters, 4);
            renderStatCardsSkeletons(desgloseCounters, 4);
            renderVendorCardsSkeletons(vendedoresDetail, 3);
        }
        renderTableRowsSkeletons(ventasTbody, Math.min(state.currentLimit, 8), 9);

        try {
            if (reloadGeneralStats) {
                const [prodResp, statsResp] = await Promise.all([
                    api.products.list({ bypassCache, signal }),
                    api.sales.getStatistics({ limit: state.currentLimit, page: state.currentPage, bypassCache, signal })
                ]);

                const productos = Array.isArray(prodResp) ? prodResp : (prodResp?.data || []);
                const statsData = statsResp?.data || statsResp || {};

                state.productosCache = productos;
                state.datosVentas = {
                    resumen: statsData.resumen || null,
                    vendedores: statsData.vendedores || [],
                    ventas: statsData.ventas || []
                };

                renderResumen();
                renderVendedores();
                populateFilterOptions();
                bindFilterListenersOnce();
            } else {
                const vendQuery = filtroVendedor?.value || '';
                const clienteQuery = (filtroCliente?.value || '').trim();
                const ventasResp = await api.sales.listAll({
                    limit: state.currentLimit,
                    page: state.currentPage,
                    vendedor: vendQuery,
                    cliente: clienteQuery,
                    bypassCache,
                    signal
                });
                const list = Array.isArray(ventasResp) ? ventasResp : (ventasResp?.data || []);
                state.datosVentas.ventas = Array.isArray(list) ? list : [];
            }

            renderVentas();
            updatePaginationUI();
        } catch (err) {
            if (err.name === 'AbortError') return;
            showToast(`Error al cargar estadísticas: ${err.message}`, 'error');
        }
    }

    function renderDonaciones() {
        if (!donacionesTbody) return;
        clearChildren(donacionesTbody);

        if (!state.donations || state.donations.length === 0) {
            donacionesTbody.appendChild(
                el('tr', {}, [
                    el('td', { colspan: 6, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No se registraron donaciones aún' })
                ])
            );
            return;
        }

        const frag = document.createDocumentFragment();
        state.donations.forEach((d) => {
            const pagoIcon = d.payment_method === 'efectivo'
                ? icon('payments', null, 'Efectivo')
                : icon('account_balance', null, 'Transferencia');
            const fecha = d.created_at ? new Date(d.created_at).toLocaleDateString() : '-';

            frag.appendChild(
                el('tr', {}, [
                    el('td', { text: `#${d.id}` }),
                    el('td', { text: d.nombre || 'Anónimo' }),
                    el('td', { text: d.telefono ? String(d.telefono) : '-' }),
                    el('td', {}, [el('strong', { text: `$${parseArgentinoFloat(d.monto).toFixed(2)}` })]),
                    el('td', {}, [pagoIcon]),
                    el('td', { text: fecha })
                ])
            );
        });
        donacionesTbody.appendChild(frag);
    }

    function updateDonationsPaginationUI() {
        setText('currentDonationsPageDisplay', `Página ${state.donationsPage}`);
        const prev = document.getElementById('btnPrevDonationsPage');
        const next = document.getElementById('btnNextDonationsPage');
        if (prev) {
            prev.disabled = state.donationsPage <= 1;
            prev.classList.toggle('disabled', state.donationsPage <= 1);
        }
        if (next) {
            const hasLess = (state.donations || []).length < state.donationsLimit;
            next.disabled = hasLess;
            next.classList.toggle('disabled', hasLess);
        }
    }

    async function loadDonaciones({ bypassCache = false } = {}) {
        if (!donacionesTbody) return;
        if (state.donationsAbortController) {
            state.donationsAbortController.abort();
        }
        state.donationsAbortController = new AbortController();
        const { signal } = state.donationsAbortController;

        renderTableRowsSkeletons(donacionesTbody, 5, 6);
        try {
            const resp = await api.donations.list({
                limit: state.donationsLimit,
                page: state.donationsPage,
                bypassCache,
                signal
            });
            const list = Array.isArray(resp) ? resp : (resp?.data || []);
            state.donations = Array.isArray(list) ? list : [];
            state.donationsLoaded = true;
            renderDonaciones();
            updateDonationsPaginationUI();
        } catch (err) {
            if (err.name === 'AbortError') return;
            showToast(`Error al cargar donaciones: ${err.message}`, 'error');
        }
    }

    // Internal sub-tab switching (Resumen | Vendedores | Todas las Ventas | Donaciones)
    function activateSubtab(tab) {
        if (!tab) return;
        const tabEl = document.getElementById(`tab-${tab}`);
        if (!tabEl) return;
        document.querySelectorAll('.tab-content').forEach((c) => c.classList.remove('active'));
        tabEl.classList.add('active');
        document.querySelectorAll('.general-subtab-btn').forEach((b) => {
            b.classList.toggle('active', b.dataset.subtab === tab);
        });
        if (tab === 'donaciones' && !state.donationsLoaded) {
            loadDonaciones();
        }
    }

    document.getElementById('btnPrevDonationsPage')?.addEventListener('click', () => {
        if (state.donationsPage > 1) {
            state.donationsPage--;
            updateDonationsPaginationUI();
            loadDonaciones();
        }
    });
    document.getElementById('btnNextDonationsPage')?.addEventListener('click', () => {
        if ((state.donations || []).length === state.donationsLimit) {
            state.donationsPage++;
            updateDonationsPaginationUI();
            loadDonaciones();
        }
    });

    const initialTab = new URLSearchParams(window.location.search).get('tab') || 'resumen';
    activateSubtab(initialTab);

    document.querySelectorAll('.general-subtab-btn').forEach((btn) => {
        btn.addEventListener('click', () => {
            const tab = btn.dataset.subtab;
            const newUrl = new URL(window.location.href);
            newUrl.searchParams.set('tab', tab);
            window.history.pushState({}, '', newUrl);
            activateSubtab(tab);
        });
    });

    preventActiveNavReload();
    auth.syncFooterStatus(footerUserBadge);
    loadData({ reloadGeneralStats: true });

    return { state, loadData };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initStatsPage());
}
