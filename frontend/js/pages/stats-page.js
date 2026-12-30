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

function setTextById(id, value) {
    const node = document.getElementById(id);
    if (node) node.textContent = String(value);
}

function getPaymentMethodMeta(method) {
    if (method === 'efectivo') return { iconName: 'payments', label: 'Efectivo' };
    if (method === 'transferencia') return { iconName: 'account_balance', label: 'Transferencia' };
    return { iconName: 'help_outline', label: 'Otro' };
}

function renderStatsCounterRows(containerEl, items, emptyText, isAccent) {
    if (!containerEl) return;
    clearChildren(containerEl);
    if (items.length === 0) {
        containerEl.appendChild(el('div', { className: 'resumen-list-empty', text: emptyText }));
        return;
    }

    const maxQty = Math.max(1, ...items.map((p) => p.cantidad || 0));
    const frag = document.createDocumentFragment();
    items.forEach((prod) => {
        const pct = Math.round(((prod.cantidad || 0) / maxQty) * 100);
        const topLeft = isAccent
            ? el('span', { className: 'resumen-prod-name', text: prod.nombre })
            : el('div', { className: 'resumen-prod-info' }, [
                el('span', { className: 'resumen-prod-name', text: prod.nombre }),
                el('small', { className: 'resumen-prod-meta', text: `${formatCurrency(prod.precio || 0)} c/u` })
            ]);
        const qtyClass = isAccent ? 'resumen-prod-qty resumen-prod-qty-accent' : 'resumen-prod-qty';
        const qtyText = isAccent ? `${prod.cantidad} u.` : String(prod.cantidad);
        const fillClass = isAccent ? 'resumen-prod-bar-fill resumen-prod-bar-accent' : 'resumen-prod-bar-fill';

        frag.appendChild(
            el('div', { className: 'resumen-prod-row' }, [
                el('div', { className: 'resumen-prod-top' }, [
                    topLeft,
                    el('span', { className: qtyClass, text: qtyText })
                ]),
                el('div', { className: 'resumen-prod-bar' }, [
                    el('div', { className: fillClass, style: { width: `${pct}%` } })
                ])
            ])
        );
    });
    containerEl.appendChild(frag);
}

function renderStatsProductosCounters(resumen, productosCounters, desgloseCounters) {
    if (!resumen) return;
    const vendidos = resumen.productos_vendidos || [];
    const desglosados = resumen.productos_desglosados || [];

    const totalVendidos = vendidos.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const totalDesglosados = desglosados.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const itemsLabel = totalVendidos === 1 ? 'ítem' : 'ítems';
    setTextById('totalItemsVendidos', `${totalVendidos} ${itemsLabel}`);
    setTextById('totalUnidadesDesglose', `${totalDesglosados} u.`);

    renderStatsCounterRows(productosCounters, vendidos, 'Sin ítems vendidos aún', false);
    renderStatsCounterRows(desgloseCounters, desglosados, 'Sin productos individuales aún', true);
}

function renderStatsResumen(resumen, productosCounters, desgloseCounters) {
    if (!resumen) return;
    renderStatsProductosCounters(resumen, productosCounters, desgloseCounters);

    setTextById('totalDelivery', Math.round(resumen.total_delivery || 0));
    setTextById('totalRetiro', Math.round(resumen.total_retiro || 0));
    setTextById('pendienteCobro', formatCurrency(resumen.pendiente_cobro || 0));
    setTextById('efectivoCobrado', formatCurrency(resumen.efectivo_cobrado || 0));
    setTextById('transferenciaCobrada', formatCurrency(resumen.transferencia_cobrada || 0));
    setTextById('donacionesEfectivo', formatCurrency(resumen.donaciones_efectivo || 0));
    setTextById('donacionesTransferencia', formatCurrency(resumen.donaciones_transferencia || 0));
    setTextById('totalCobrado', formatCurrency(resumen.total_cobrado || 0));
    setTextById('ventasSinPagar', Math.round(resumen.ventas_sin_pagar || 0));
    setTextById('ventasPagadas', Math.round(resumen.ventas_pagadas || 0));
    setTextById('ventasEntregadas', Math.round(resumen.ventas_entregadas || 0));
    setTextById('totalVentas', Math.round(resumen.ventas_totales || 0));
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

function sortAndFilterVendedores(vendedores, orderBy, nombreFilter) {
    return vendedores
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
}

function buildVendedorDeudoresSection(deudores) {
    if (deudores.length === 0) {
        return el('div', { className: 'vendedor-pagado-completo' }, [
            icon('check_circle', { fontSize: '18px', color: '#2e7d32' }),
            ' Todos los clientes pagaron'
        ]);
    }
    return el('details', { className: 'vendedor-deudores' }, [
        el('summary', { className: 'vendedor-deudores-summary' }, [
            icon('warning', { fontSize: '18px', color: 'var(--md-sys-color-error)' }),
            el('span', { text: `Clientes que no pagaron (${deudores.length})` })
        ]),
        el('div', { className: 'deudores-list' }, deudores.map((d) => {
            const { iconName, label } = getPaymentMethodMeta(d.payment_method);
            return el('div', { className: 'deuda-item-mobile' }, [
                el('div', { className: 'deuda-info' }, [
                    el('strong', { text: d.cliente || 'Sin cliente' }),
                    el('span', { className: 'deuda-metodo', style: { display: 'flex', alignItems: 'center', gap: '4px' } }, [
                        icon(iconName, { fontSize: '15px' }),
                        ` ${label}`
                    ])
                ]),
                el('div', { className: 'deuda-monto', text: `$${parseArgentinoFloat(d.total).toFixed(2)}` })
            ]);
        }))
    ]);
}

function buildVendedorProductSection(title, iconName, badgeText, items, emptyText) {
    const body = items.length > 0
        ? el('div', { className: 'vendedor-product-list' }, items.map((p) => el('div', { className: 'vendedor-product-row' }, [
            el('span', { className: 'vendedor-product-name', text: p.nombre }),
            el('span', { className: 'vendedor-product-qty', text: String(p.cantidad) })
        ])))
        : el('div', { className: 'vendedor-empty-note', text: emptyText });

    return el('div', { className: 'vendedor-section' }, [
        el('div', { className: 'vendedor-section-header' }, [
            el('span', { className: 'vendedor-section-title' }, [
                icon(iconName, { fontSize: '16px' }),
                ` ${title}`
            ]),
            el('span', { className: 'vendedor-section-badge', text: badgeText })
        ]),
        body
    ]);
}

function buildVendedorCard(v) {
    const cantidad = Math.round(v.cantidad || 0);
    const prods = v.productos_vendidos || [];
    const desglose = v.productos_desglosados || [];
    const totalItemsVendidos = prods.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const totalUnidades = desglose.reduce((sum, p) => sum + (p.cantidad || 0), 0);
    const ventasLabel = cantidad === 1 ? 'Venta' : 'Ventas';

    const cardChildren = [
        el('div', { className: 'vendedor-card-header' }, [
            el('h3', { className: 'vendedor-card-title' }, [
                icon('person'),
                ` ${v.nombre}`
            ]),
            el('div', { className: 'vendedor-sales-pill' }, [
                icon('receipt_long', { fontSize: '16px' }),
                `${cantidad} ${ventasLabel}`
            ])
        ]),
        buildVendedorProductSection('Ventas', 'inventory_2', `${totalItemsVendidos} ítems`, prods, 'Sin ventas registradas')
    ];

    if (desglose.length > 0) {
        cardChildren.push(buildVendedorProductSection('Productos individuales', 'shopping_bag', `${totalUnidades} u.`, desglose, ''));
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
        buildVendedorDeudoresSection(v.deudores || [])
    );

    return el('div', { className: 'vendedor-card' }, cardChildren);
}

function renderStatsVendedores(vendedoresDetail, vendedores, ordenarVendedores, filtroVendEsp) {
    if (!vendedoresDetail) return;
    clearChildren(vendedoresDetail);

    if (vendedores.length === 0) {
        vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: 'No se encontraron vendedores' }));
        return;
    }

    const nombreFilter = filtroVendEsp?.value || '';
    const filtrados = sortAndFilterVendedores(vendedores, ordenarVendedores?.value || 'ventas-desc', nombreFilter);
    if (filtrados.length === 0) {
        const msg = nombreFilter ? `No se encontró el vendedor "${nombreFilter}"` : 'No hay vendedores';
        vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: msg }));
        return;
    }

    const frag = document.createDocumentFragment();
    filtrados.forEach((v) => frag.appendChild(buildVendedorCard(v)));
    vendedoresDetail.appendChild(frag);
}

function filterStatsVentas(ventas, vendVal, entVal, pagoVal) {
    return ventas.filter((v) => {
        if (vendVal && v.vendedor !== vendVal) return false;
        if (entVal === 'delivery' && v.tipo_entrega !== 'delivery' && v.tipo_entrega !== 'envio') return false;
        if (entVal === 'retiro' && v.tipo_entrega !== 'retiro') return false;
        if (pagoVal === 'sin-pagar' && v.estado !== 'sin_pagar' && v.estado !== undefined) return false;
        if (pagoVal === 'pagada' && v.estado !== 'pagada') return false;
        return !(pagoVal === 'entregada' && v.estado !== 'entregada');
    });
}

function formatStatsItemSummary(items, productosCache) {
    if (!Array.isArray(items) || items.length === 0) return 'Sin items';
    return items.map((it) => {
        const p = productosCache.find((pr) => pr.id === it.product_id);
        const label = p ? p.tipo_pizza : (it.tipo || `Producto #${it.product_id}`);
        return `${it.cantidad}x ${label}`;
    }).join(', ');
}

function buildStatsVentaRow(v, productosCache) {
    const estadoClass = !v.estado || v.estado === 'sin_pagar' || v.estado === 'sin pagar'
        ? 'sin-pagar'
        : String(v.estado).replace('_', '-');

    const pagoIcon = v.payment_method === 'efectivo'
        ? icon('payments', null, 'Efectivo')
        : icon('account_balance', null, 'Transferencia');

    const entregaIcon = v.tipo_entrega === 'envio' || v.tipo_entrega === 'delivery'
        ? icon('local_shipping', null, 'Delivery')
        : icon('storefront', null, 'Retiro');

    return el('tr', {}, [
        el('td', { text: String(v.id) }),
        el('td', { text: v.vendedor || '' }),
        el('td', { text: v.cliente || '' }),
        el('td', { text: v.telefono_cliente ? String(v.telefono_cliente) : '-' }),
        el('td', { style: { fontSize: '12px' }, text: formatStatsItemSummary(v.items, productosCache) }),
        el('td', {}, [el('strong', { text: `$${parseArgentinoFloat(v.total).toFixed(2)}` })]),
        el('td', {}, [el('span', { className: `estado-badge ${estadoClass}`, text: formatEstado(v.estado) })]),
        el('td', {}, [pagoIcon]),
        el('td', {}, [entregaIcon])
    ]);
}

function renderStatsVentas(ventasTbody, state, filtroVendedor, filtroEntrega, filtroPago) {
    if (!ventasTbody) return;
    clearChildren(ventasTbody);

    const filtradas = filterStatsVentas(
        state.datosVentas.ventas || [],
        filtroVendedor?.value || '',
        filtroEntrega?.value || '',
        filtroPago?.value || ''
    );

    if (filtradas.length === 0) {
        ventasTbody.appendChild(
            el('tr', {}, [
                el('td', { colspan: 9, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No se encontraron ventas' })
            ])
        );
        return;
    }

    const frag = document.createDocumentFragment();
    filtradas.forEach((v) => frag.appendChild(buildStatsVentaRow(v, state.productosCache)));
    ventasTbody.appendChild(frag);
}

function renderStatsDonaciones(donacionesTbody, donations) {
    if (!donacionesTbody) return;
    clearChildren(donacionesTbody);

    if (!donations || donations.length === 0) {
        donacionesTbody.appendChild(
            el('tr', {}, [
                el('td', { colspan: 6, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No se registraron donaciones aún' })
            ])
        );
        return;
    }

    const frag = document.createDocumentFragment();
    donations.forEach((d) => {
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

function updateStatsPaginationUI(displayId, prevId, nextId, page, itemsLength, limit) {
    setTextById(displayId, `Página ${page}`);
    const prev = document.getElementById(prevId);
    const next = document.getElementById(nextId);
    if (prev) {
        prev.disabled = page <= 1;
        prev.classList.toggle('disabled', page <= 1);
    }
    if (next) {
        const hasLess = itemsLength < limit;
        next.disabled = hasLess;
        next.classList.toggle('disabled', hasLess);
    }
}

function populateStatsFilterOptions(filtroVendedor, optgroupVendedores, vendedores) {
    if (filtroVendedor && vendedores) {
        while (filtroVendedor.options.length > 1) filtroVendedor.remove(1);
        const names = vendedores.filter((v) => (v.cantidad || 0) > 0).map((v) => v.nombre).sort();
        const frag = document.createDocumentFragment();
        names.forEach((n) => frag.appendChild(el('option', { value: n, text: n })));
        filtroVendedor.appendChild(frag);
    }
    if (optgroupVendedores) {
        clearChildren(optgroupVendedores);
        const list = [...(vendedores || [])].sort((a, b) => a.nombre.localeCompare(b.nombre, 'es'));
        const frag = document.createDocumentFragment();
        list.forEach((v) => {
            const count = v.cantidad || 0;
            const label = count === 1 ? 'venta' : 'ventas';
            frag.appendChild(el('option', { value: v.nombre, text: `${v.nombre} (${count} ${label})` }));
        });
        optgroupVendedores.appendChild(frag);
    }
}

function bindStatsFilterListeners(dom, state, storage, callbacks) {
    if (state.filtersInitialized) return;
    state.filtersInitialized = true;

    const debouncedClienteSearch = debounce(() => {
        state.currentPage = 1;
        callbacks.updatePagination();
        callbacks.loadSalesPage();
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
        callbacks.loadSalesPage();
    });

    dom.filtroVendedor?.addEventListener('change', () => {
        state.currentPage = 1;
        callbacks.loadSalesPage();
    });
    dom.filtroEntrega?.addEventListener('change', callbacks.renderVentas);
    dom.filtroPago?.addEventListener('change', callbacks.renderVentas);
    dom.ordenarVendedores?.addEventListener('change', callbacks.renderVendedores);
    dom.filtroVendEsp?.addEventListener('change', callbacks.renderVendedores);

    document.getElementById('btnPrevPage')?.addEventListener('click', () => {
        if (state.currentPage <= 1) return;
        state.currentPage -= 1;
        callbacks.updatePagination();
        callbacks.loadSalesPage();
    });
    document.getElementById('btnNextPage')?.addEventListener('click', () => {
        if ((state.datosVentas.ventas || []).length !== state.currentLimit) return;
        state.currentPage += 1;
        callbacks.updatePagination();
        callbacks.loadSalesPage();
    });
    dom.filtroLimit?.addEventListener('change', (e) => {
        state.currentLimit = Number.parseInt(e.target.value, 10) || 10;
        storage.setPreference(PREF_PAGE_LIMIT, state.currentLimit);
        state.currentPage = 1;
        callbacks.updatePagination();
        callbacks.loadSalesPage();
    });
}

function bindStatsSubtabs(loadDonaciones) {
    function activateSubtab(tab) {
        if (!tab) return;
        const tabEl = document.getElementById(`tab-${tab}`);
        if (!tabEl) return;
        document.querySelectorAll('.tab-content').forEach((c) => c.classList.remove('active'));
        tabEl.classList.add('active');
        document.querySelectorAll('.general-subtab-btn').forEach((b) => {
            b.classList.toggle('active', b.dataset.subtab === tab);
        });
        if (tab === 'donaciones') {
            loadDonaciones();
        }
    }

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
}

async function loadInitialStatsBundle(dom, state, api, storage, callbacks, { bypassCache, signal }) {
    const [prodResp, statsResp] = await Promise.all([
        api.products.list({ bypassCache, signal }),
        api.sales.getStatistics({ limit: state.currentLimit, page: state.currentPage, bypassCache, signal })
    ]);
    const statsData = statsResp?.data || statsResp || {};
    state.productosCache = Array.isArray(prodResp) ? prodResp : (prodResp?.data || []);
    state.datosVentas = {
        resumen: statsData.resumen || null,
        vendedores: statsData.vendedores || [],
        ventas: statsData.ventas || []
    };
    callbacks.renderResumen();
    callbacks.renderVendedores();
    populateStatsFilterOptions(dom.filtroVendedor, dom.optgroupVendedores, state.datosVentas.vendedores);
    bindStatsFilterListeners(dom, state, storage, {
        updatePagination: callbacks.updatePagination,
        loadSalesPage: () => callbacks.loadData({ reloadGeneralStats: false }),
        renderVentas: callbacks.renderVentas,
        renderVendedores: callbacks.renderVendedores
    });
}

async function loadFilteredStatsSales(dom, state, api, { bypassCache, signal }) {
    const ventasResp = await api.sales.listAll({
        limit: state.currentLimit,
        page: state.currentPage,
        vendedor: dom.filtroVendedor?.value || '',
        cliente: (dom.filtroCliente?.value || '').trim(),
        bypassCache,
        signal
    });
    const list = Array.isArray(ventasResp) ? ventasResp : (ventasResp?.data || []);
    state.datosVentas.ventas = Array.isArray(list) ? list : [];
}

async function fetchStatsData(dom, state, api, storage, callbacks, { reloadGeneralStats = true, bypassCache = false } = {}) {
    state.salesAbortController?.abort();
    state.salesAbortController = new AbortController();
    const { signal } = state.salesAbortController;

    if (reloadGeneralStats) {
        renderStatCardsSkeletons(dom.productosCounters, 4);
        renderStatCardsSkeletons(dom.desgloseCounters, 4);
        renderVendorCardsSkeletons(dom.vendedoresDetail, 3);
    }
    renderTableRowsSkeletons(dom.ventasTbody, Math.min(state.currentLimit, 8), 9);

    try {
        if (reloadGeneralStats) {
            await loadInitialStatsBundle(dom, state, api, storage, callbacks, { bypassCache, signal });
        } else {
            await loadFilteredStatsSales(dom, state, api, { bypassCache, signal });
        }
        callbacks.renderVentas();
        callbacks.updatePagination();
    } catch (err) {
        if (err.name === 'AbortError') return;
        showToast(`Error al cargar estadísticas: ${err.message}`, 'error');
    }
}

async function fetchStatsDonations(dom, state, api, updateDonationsPagination, { bypassCache = false } = {}) {
    if (!dom.donacionesTbody) return;
    state.donationsAbortController?.abort();
    state.donationsAbortController = new AbortController();
    const { signal } = state.donationsAbortController;

    renderTableRowsSkeletons(dom.donacionesTbody, 5, 6);
    try {
        const resp = await api.donations.list({ limit: state.donationsLimit, page: state.donationsPage, bypassCache, signal });
        const list = Array.isArray(resp) ? resp : (resp?.data || []);
        state.donations = Array.isArray(list) ? list : [];
        state.donationsLoaded = true;
        renderStatsDonaciones(dom.donacionesTbody, state.donations);
        updateDonationsPagination();
    } catch (err) {
        if (err.name === 'AbortError') return;
        showToast(`Error al cargar donaciones: ${err.message}`, 'error');
    }
}

function getStatsDom() {
    return {
        productosCounters: document.getElementById('productosCounters'),
        desgloseCounters: document.getElementById('productosDesglosadosCounters'),
        vendedoresDetail: document.getElementById('vendedoresDetail'),
        ventasTbody: document.getElementById('ventasTableBody'),
        donacionesTbody: document.getElementById('donacionesTableBody'),
        filtroCliente: document.getElementById('filtroCliente'),
        clearClienteBtn: document.getElementById('btnClearFiltroCliente'),
        filtroVendedor: document.getElementById('filtroVendedor'),
        filtroEntrega: document.getElementById('filtroEntrega'),
        filtroPago: document.getElementById('filtroPago'),
        filtroLimit: document.getElementById('filtroLimitVentas'),
        ordenarVendedores: document.getElementById('ordenarVendedores'),
        filtroVendEsp: document.getElementById('filtroVendedorEspecifico'),
        optgroupVendedores: document.getElementById('optgroupVendedores'),
        footerUserBadge: document.getElementById('userStatusFooter')
    };
}

function bindDonationsPagination(state, updateDonationsPagination, loadDonaciones) {
    document.getElementById('btnPrevDonationsPage')?.addEventListener('click', () => {
        if (state.donationsPage <= 1) return;
        state.donationsPage -= 1;
        updateDonationsPagination();
        loadDonaciones();
    });
    document.getElementById('btnNextDonationsPage')?.addEventListener('click', () => {
        if ((state.donations || []).length !== state.donationsLimit) return;
        state.donationsPage += 1;
        updateDonationsPagination();
        loadDonaciones();
    });
}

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

    const dom = getStatsDom();
    if (dom.filtroLimit) dom.filtroLimit.value = String(state.currentLimit);

    const renderResumen = () => renderStatsResumen(state.datosVentas.resumen, dom.productosCounters, dom.desgloseCounters);
    const renderVendedores = () => renderStatsVendedores(dom.vendedoresDetail, state.datosVentas.vendedores || [], dom.ordenarVendedores, dom.filtroVendEsp);
    const renderVentas = () => renderStatsVentas(dom.ventasTbody, state, dom.filtroVendedor, dom.filtroEntrega, dom.filtroPago);
    const updatePagination = () => updateStatsPaginationUI('currentPageDisplay', 'btnPrevPage', 'btnNextPage', state.currentPage, (state.datosVentas.ventas || []).length, state.currentLimit);
    const updateDonationsPagination = () => updateStatsPaginationUI('currentDonationsPageDisplay', 'btnPrevDonationsPage', 'btnNextDonationsPage', state.donationsPage, (state.donations || []).length, state.donationsLimit);

    const loadData = (opts = {}) => fetchStatsData(dom, state, api, storage, {
        renderResumen, renderVendedores, renderVentas, updatePagination, loadData
    }, opts);
    const loadDonaciones = (opts = {}) => fetchStatsDonations(dom, state, api, updateDonationsPagination, opts);

    bindDonationsPagination(state, updateDonationsPagination, loadDonaciones);
    bindStatsSubtabs(() => { if (!state.donationsLoaded) loadDonaciones().catch(() => {}); });
    preventActiveNavReload();
    auth.syncFooterStatus(dom.footerUserBadge).catch(() => {});
    loadData({ reloadGeneralStats: true }).catch(() => {});

    return { state, loadData };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initStatsPage());
}
