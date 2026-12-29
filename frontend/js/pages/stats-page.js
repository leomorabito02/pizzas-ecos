import { createAppContainer } from '../core/container.js';
import {
    clearChildren,
    el,
    formatEstado,
    icon,
    parseArgentinoFloat,
    preventActiveNavReload
} from '../core/dom.js';
import { setButtonLoading, showToast } from '../ui/feedback.js';
import {
    renderStatCardsSkeletons,
    renderTableRowsSkeletons,
    renderVendorCardsSkeletons
} from '../ui/skeletons.js';

const PREF_PAGE_LIMIT = 'statsPageLimit';

export function initStatsPage(container = createAppContainer()) {
    const { api, storage, auth } = container;

    const state = {
        datosVentas: { resumen: null, vendedores: [], ventas: [], clientesPorVendedor: {} },
        productosCache: [],
        ventaEnEdicion: null,
        currentPage: 1,
        currentLimit: storage.getPreference(PREF_PAGE_LIMIT, 10) || 10,
        filtersInitialized: false,
        salesAbortController: null,
        isSavingEdit: false
    };

    const productosCounters = document.getElementById('productosCounters');
    const desgloseCounters = document.getElementById('productosDesglosadosCounters');
    const vendedoresDetail = document.getElementById('vendedoresDetail');
    const ventasTbody = document.getElementById('ventasTableBody');
    const filtroVendedor = document.getElementById('filtroVendedor');
    const filtroEntrega = document.getElementById('filtroEntrega');
    const filtroPago = document.getElementById('filtroPago');
    const filtroLimit = document.getElementById('filtroLimitVentas');
    const filtroEstadoVend = document.getElementById('filtroEstadoVendedores');
    const filtroVendEsp = document.getElementById('filtroVendedorEspecifico');
    const optgroupVendedores = document.getElementById('optgroupVendedores');
    const modalEditar = document.getElementById('modalEditarVenta');
    const saveEditBtn = document.querySelector('.btn-guardar-cambios');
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

        if (productosCounters) {
            clearChildren(productosCounters);
            const frag = document.createDocumentFragment();
            (resumen.productos_vendidos || []).forEach((prod) => {
                frag.appendChild(
                    el('div', { className: 'stat-card' }, [
                        el('div', { className: 'stat-label', text: prod.nombre }),
                        el('div', { className: 'stat-value', text: String(prod.cantidad) }),
                        el('div', {
                            style: { fontSize: '12px', color: '#666', marginTop: '5px' },
                            text: `$${(prod.precio || 0).toFixed(2)} c/u`
                        })
                    ])
                );
            });
            productosCounters.appendChild(frag);
        }

        if (desgloseCounters) {
            clearChildren(desgloseCounters);
            const frag = document.createDocumentFragment();
            (resumen.productos_desglosados || []).forEach((prod) => {
                frag.appendChild(
                    el('div', { className: 'stat-card' }, [
                        el('div', { className: 'stat-label', text: prod.nombre }),
                        el('div', { className: 'stat-value', text: String(prod.cantidad) }),
                        el('div', {
                            style: { fontSize: '12px', color: '#666', marginTop: '5px' },
                            text: 'Unidades individuales'
                        })
                    ])
                );
            });
            desgloseCounters.appendChild(frag);
        }
    }

    function renderResumen() {
        const r = state.datosVentas.resumen;
        if (!r) return;
        renderProductosCounters();

        setText('totalDelivery', Math.round(r.total_delivery || 0));
        setText('totalRetiro', Math.round(r.total_retiro || 0));
        setText('pendienteCobro', `$${(r.pendiente_cobro || 0).toFixed(2)}`);
        setText('efectivoCobrado', `$${(r.efectivo_cobrado || 0).toFixed(2)}`);
        setText('transferenciaCobrada', `$${(r.transferencia_cobrada || 0).toFixed(2)}`);
        setText('totalCobrado', `$${(r.total_cobrado || 0).toFixed(2)}`);
        setText('ventasSinPagar', Math.round(r.ventas_sin_pagar || 0));
        setText('ventasPagadas', Math.round(r.ventas_pagadas || 0));
        setText('ventasEntregadas', Math.round(r.ventas_entregadas || 0));
        setText('totalVentas', Math.round(r.ventas_totales || 0));
    }

    function renderVendedores() {
        if (!vendedoresDetail) return;
        clearChildren(vendedoresDetail);

        const vendedores = state.datosVentas.vendedores || [];
        if (vendedores.length === 0) {
            vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: 'No se encontraron vendedores' }));
            return;
        }

        const estadoFilter = filtroEstadoVend?.value || '';
        const nombreFilter = filtroVendEsp?.value || '';

        const filtrados = vendedores.filter((v) => {
            const hasSales = (v.cantidad || 0) > 0;
            if (estadoFilter === 'con-ventas' && !hasSales) return false;
            if (estadoFilter === 'sin-ventas' && hasSales) return false;
            if (nombreFilter && v.nombre !== nombreFilter) return false;
            return true;
        });

        if (filtrados.length === 0) {
            const msg = estadoFilter === 'con-ventas'
                ? 'No hay vendedores con ventas'
                : estadoFilter === 'sin-ventas'
                    ? 'No hay vendedores sin ventas'
                    : nombreFilter
                        ? `No se encontró el vendedor "${nombreFilter}"`
                        : 'No hay vendedores';
            vendedoresDetail.appendChild(el('div', { style: { padding: '20px', textAlign: 'center', color: '#999' }, text: msg }));
            return;
        }

        const frag = document.createDocumentFragment();
        filtrados.forEach((v) => {
            const cantidad = Math.round(v.cantidad || 0);
            const prods = v.productos_vendidos || [];
            const deudores = v.deudores || [];

            const prodNodes = prods.length > 0
                ? prods.map((p) => el('div', { className: 'vendedor-stat' }, [
                    el('span', { className: 'vendedor-stat-label' }, [
                        icon('local_pizza', { fontSize: '16px', verticalAlign: 'middle', marginRight: '4px' }),
                        ` ${p.nombre}:`
                    ]),
                    el('span', { className: 'vendedor-stat-value', text: String(p.cantidad) })
                ]))
                : [el('div', { className: 'vendedor-stat', style: { gridColumn: 'span 3', textAlign: 'center', color: '#999' }, text: 'Sin productos vendidos' })];

            const deudoresSection = deudores.length > 0
                ? el('div', { className: 'vendedor-deudores' }, [
                    el('h4', { style: { margin: '0 0 8px 0', fontSize: '14px', display: 'flex', alignItems: 'center', gap: '4px' } }, [
                        icon('warning', { color: 'var(--md-sys-color-error)' }),
                        ` Clientes que no pagaron (${deudores.length})`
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
                                    icon(methodIcon, { fontSize: '16px' }),
                                    ` ${methodLabel}`
                                ])
                            ]),
                            el('div', { className: 'deuda-monto', text: `$${parseArgentinoFloat(d.total).toFixed(2)}` })
                        ]);
                    }))
                ])
                : el('div', { className: 'vendedor-pagado-completo', style: { display: 'flex', alignItems: 'center', gap: '4px' } }, [
                    icon('check_circle', { color: '#4CAF50' }),
                    ' Todos los clientes pagaron'
                ]);

            const card = el('div', { className: 'vendedor-card' }, [
                el('div', {
                    style: {
                        display: 'flex',
                        justifyContent: 'space-between',
                        alignItems: 'center',
                        marginBottom: '16px',
                        borderBottom: '1px solid var(--md-sys-color-outline-variant)',
                        paddingBottom: '12px'
                    }
                }, [
                    el('h3', { style: { margin: '0', fontSize: '18px', display: 'flex', alignItems: 'center', gap: '8px' } }, [
                        icon('person'),
                        ` ${v.nombre}`
                    ]),
                    el('div', {
                        style: {
                            background: 'var(--md-sys-color-primary-container)',
                            color: 'var(--md-sys-color-on-primary-container)',
                            padding: '4px 12px',
                            borderRadius: '16px',
                            fontWeight: '600',
                            fontSize: '14px',
                            display: 'flex',
                            alignItems: 'center',
                            gap: '6px'
                        }
                    }, [
                        icon('receipt_long', { fontSize: '18px' }),
                        `${cantidad} ${cantidad === 1 ? 'Venta' : 'Ventas'}`
                    ])
                ]),
                el('div', { className: 'vendedor-stats-grid', style: { gridTemplateColumns: 'repeat(auto-fit, minmax(120px, 1fr))' } }, prodNodes),
                buildDesgloseBlock('vendedor-desglose-deuda', 'schedule', 'Monto sin pagar', v.deuda || 0, v.deuda_efectivo || 0, v.deuda_transferencia || 0),
                buildDesgloseBlock('vendedor-desglose-pago', 'check_circle', 'Monto pagado', v.pagado || 0, v.pagado_efectivo || 0, v.pagado_transferencia || 0),
                el('div', { className: 'vendedor-total' }, [
                    el('span', { className: 'vendedor-stat-label' }, [
                        icon('monetization_on', { fontSize: '16px', verticalAlign: 'middle', marginRight: '4px' }),
                        ' Total vendedor:'
                    ]),
                    el('span', { className: 'vendedor-stat-value', text: `$${(v.total || 0).toFixed(2)}` })
                ]),
                deudoresSection
            ]);
            frag.appendChild(card);
        });
        vendedoresDetail.appendChild(frag);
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
                    el('td', { colspan: 10, style: { textAlign: 'center', padding: '20px', color: '#999' }, text: 'No se encontraron ventas' })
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
                    el('td', {}, [entregaIcon]),
                    el('td', {}, [el('button', { type: 'button', className: 'btn-editar', dataset: { id: v.id }, text: 'Editar' })])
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
        const all = [...(state.datosVentas.vendedores || [])].sort((a, b) => a.nombre.localeCompare(b.nombre));
        const estadoActual = filtroEstadoVend?.value || '';
        const list = all.filter((v) => {
            if (estadoActual === 'con-ventas') return (v.cantidad || 0) > 0;
            if (estadoActual === 'sin-ventas') return (v.cantidad || 0) === 0;
            return true;
        });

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

        filtroVendedor?.addEventListener('change', () => {
            state.currentPage = 1;
            loadData({ reloadGeneralStats: false });
        });
        filtroEntrega?.addEventListener('change', renderVentas);
        filtroPago?.addEventListener('change', renderVentas);

        filtroEstadoVend?.addEventListener('change', () => {
            if (filtroVendEsp) filtroVendEsp.value = '';
            updateOptgroupVendedores();
            renderVendedores();
        });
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
        renderTableRowsSkeletons(ventasTbody, Math.min(state.currentLimit, 8), 10);

        try {
            if (reloadGeneralStats) {
                // Parallel fetch: /data already includes productos (eliminates redundant /productos request)
                const [dataResp, statsResp] = await Promise.all([
                    api.data.getInitialData({ bypassCache, signal }),
                    api.sales.getStatistics({ limit: state.currentLimit, page: state.currentPage, bypassCache, signal })
                ]);

                const initialData = dataResp?.data || dataResp || {};
                const statsData = statsResp?.data || statsResp || {};

                state.productosCache = initialData.productos || [];
                state.datosVentas = {
                    clientesPorVendedor: initialData.clientesPorVendedor || {},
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
                const ventasResp = await api.sales.listAll({
                    limit: state.currentLimit,
                    page: state.currentPage,
                    vendedor: vendQuery,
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

    // ---- Modal Editing (safe DOM, canonical PUT /api/v1/ventas/{id}) ----

    function renderEditProducts() {
        const containerEl = document.getElementById('productosEditables');
        if (!containerEl) return;
        clearChildren(containerEl);

        const items = (state.ventaEnEdicion?.items || []);
        const visible = items.map((item, idx) => ({ item, idx })).filter(({ item }) => !item._eliminar);
        if (visible.length === 0) {
            containerEl.appendChild(el('p', { style: { color: '#999', textAlign: 'center', padding: '20px' }, text: 'Sin productos' }));
            return;
        }

        const frag = document.createDocumentFragment();
        visible.forEach(({ item, idx }) => {
            frag.appendChild(
                el('div', { className: 'producto-editable-row' }, [
                    el('div', { className: 'nombre', text: item.tipo || item.tipo_pizza || 'Producto' }),
                    el('div', { className: 'cantidad' }, [
                        el('input', { type: 'number', id: `cant-${idx}`, min: 1, value: item.cantidad })
                    ]),
                    el('button', {
                        type: 'button',
                        className: 'btn-eliminar-item-modal',
                        dataset: { removeEditIndex: idx },
                        text: '✕ Quitar'
                    })
                ])
            );
        });
        containerEl.appendChild(frag);
    }

    function openEditModal(ventaId) {
        const venta = (state.datosVentas.ventas || []).find((v) => v.id === ventaId);
        if (!venta) return;

        state.ventaEnEdicion = JSON.parse(JSON.stringify(venta));
        setText('modalEditarTitle', `Editar venta de ${venta.vendedor || 'Vendedor'}`);

        const clienteEl = document.getElementById('editarCliente');
        const telEl = document.getElementById('editarTelefono');
        if (clienteEl) clienteEl.value = venta.cliente || '';
        if (telEl) telEl.value = venta.telefono_cliente || '';

        const estadoEl = document.getElementById('editarEstado');
        const pagoEl = document.getElementById('editarPago');
        const entregaEl = document.getElementById('editarEntrega');
        if (estadoEl) estadoEl.value = venta.estado || 'sin_pagar';
        if (pagoEl) pagoEl.value = venta.payment_method || 'efectivo';
        if (entregaEl) entregaEl.value = venta.tipo_entrega === 'delivery' ? 'envio' : (venta.tipo_entrega || 'envio');

        // Populate vendor customers dropdown
        const drop = document.getElementById('clientesDropdownEditar');
        const list = document.getElementById('clientesListEditar');
        if (drop && list) {
            clearChildren(list);
            const clientes = state.datosVentas.clientesPorVendedor?.[venta.vendedor] || [];
            if (clientes.length > 0) {
                const frag = document.createDocumentFragment();
                clientes.forEach((c) => {
                    const nombre = typeof c === 'string' ? c : c.nombre;
                    const telefono = typeof c === 'string' ? '' : (c.telefono || '');
                    frag.appendChild(el('div', { className: 'cliente-item', dataset: { nombre, telefono }, text: nombre }));
                });
                list.appendChild(frag);
                drop.classList.remove('hidden');
            } else {
                drop.classList.add('hidden');
            }
        }

        // Populate add-product selector
        const selectNuevo = document.getElementById('nuevoProductoSelect');
        if (selectNuevo) {
            clearChildren(selectNuevo);
            selectNuevo.appendChild(el('option', { value: '', text: 'Selecciona producto para agregar...' }));
            const frag = document.createDocumentFragment();
            state.productosCache.forEach((p) => {
                frag.appendChild(el('option', { value: p.id, text: `${p.tipo_pizza} - $${p.precio}` }));
            });
            selectNuevo.appendChild(frag);
        }

        renderEditProducts();
        modalEditar?.classList.remove('hidden');
    }

    function closeEditModal() {
        modalEditar?.classList.add('hidden');
        state.ventaEnEdicion = null;
    }

    async function saveEditChanges() {
        if (!state.ventaEnEdicion || state.isSavingEdit) return;

        const estado = document.getElementById('editarEstado')?.value || '';
        const pago = document.getElementById('editarPago')?.value || '';
        const entrega = document.getElementById('editarEntrega')?.value || '';
        const cliente = (document.getElementById('editarCliente')?.value || '').trim();
        const rawPhone = (document.getElementById('editarTelefono')?.value || '').replace(/\D/g, '');
        const telefono = rawPhone ? parseInt(rawPhone, 10) || 0 : 0;

        if (!cliente) {
            showToast('El cliente no puede estar vacío', 'error');
            return;
        }

        const productosActualizados = [];
        const productosAEliminar = [];

        (state.ventaEnEdicion.items || []).forEach((item, index) => {
            if (item._eliminar) {
                if (item.detalle_id) productosAEliminar.push(item.detalle_id);
                return;
            }
            const cantInput = document.getElementById(`cant-${index}`);
            const nuevaCantidad = parseInt(cantInput?.value || item.cantidad, 10) || 0;
            if (nuevaCantidad > 0) {
                productosActualizados.push({
                    detalle_id: item.detalle_id || null,
                    producto_id: item.product_id || item.id,
                    cantidad: nuevaCantidad
                });
            }
        });

        const payload = {
            estado,
            payment_method: pago,
            tipo_entrega: entrega,
            cliente,
            telefono_cliente: telefono,
            productos: productosActualizados,
            ...(productosAEliminar.length > 0 ? { productos_eliminar: productosAEliminar } : {})
        };

        state.isSavingEdit = true;
        setButtonLoading(saveEditBtn, true, 'Guardando...');
        try {
            await api.sales.update(state.ventaEnEdicion.id, payload);
            showToast('Venta actualizada correctamente', 'success');
            closeEditModal();
            await loadData({ reloadGeneralStats: true, bypassCache: true });
        } catch (err) {
            showToast(`Error al actualizar: ${err.message}`, 'error');
        } finally {
            state.isSavingEdit = false;
            setButtonLoading(saveEditBtn, false);
        }
    }

    // Event delegation
    ventasTbody?.addEventListener('click', (e) => {
        const btn = e.target.closest('.btn-editar');
        if (!btn) return;
        openEditModal(parseInt(btn.dataset.id, 10));
    });

    document.getElementById('productosEditables')?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-remove-edit-index]');
        if (!btn || !state.ventaEnEdicion?.items) return;
        const idx = parseInt(btn.dataset.removeEditIndex, 10);
        if (state.ventaEnEdicion.items[idx]) {
            state.ventaEnEdicion.items[idx]._eliminar = true;
            renderEditProducts();
        }
    });

    document.getElementById('clientesListEditar')?.addEventListener('click', (e) => {
        const item = e.target.closest('.cliente-item');
        if (!item) return;
        const clienteEl = document.getElementById('editarCliente');
        const telEl = document.getElementById('editarTelefono');
        if (clienteEl) clienteEl.value = item.dataset.nombre || '';
        if (telEl) telEl.value = item.dataset.telefono || '';
        document.getElementById('clientesDropdownEditar')?.classList.add('hidden');
    });

    document.querySelector('#clientesDropdownEditar .btn-close-dropdown')?.addEventListener('click', (e) => {
        e.preventDefault();
        document.getElementById('clientesDropdownEditar')?.classList.add('hidden');
    });

    document.getElementById('btnAgregarProducto')?.addEventListener('click', () => {
        if (!state.ventaEnEdicion) return;
        const selectEl = document.getElementById('nuevoProductoSelect');
        const qtyEl = document.getElementById('nuevoProductoCantidad');
        const prodId = parseInt(selectEl?.value, 10);
        const qty = parseInt(qtyEl?.value, 10) || 1;
        if (!prodId || qty <= 0) {
            showToast('Selecciona un producto y cantidad válida', 'error');
            return;
        }
        const prod = state.productosCache.find((p) => p.id === prodId);
        if (!prod) return;
        if (!state.ventaEnEdicion.items) state.ventaEnEdicion.items = [];
        state.ventaEnEdicion.items.push({
            product_id: prod.id,
            tipo_pizza: prod.tipo_pizza,
            cantidad: qty,
            detalle_id: null
        });
        if (selectEl) selectEl.value = '';
        if (qtyEl) qtyEl.value = '1';
        renderEditProducts();
    });

    document.getElementById('btnMasProducto')?.addEventListener('click', (e) => {
        e.preventDefault();
        const input = document.getElementById('nuevoProductoCantidad');
        if (input) input.value = String((parseInt(input.value, 10) || 1) + 1);
    });
    document.getElementById('btnMenosProducto')?.addEventListener('click', (e) => {
        e.preventDefault();
        const input = document.getElementById('nuevoProductoCantidad');
        if (input && parseInt(input.value, 10) > 1) input.value = String(parseInt(input.value, 10) - 1);
    });

    document.querySelector('.btn-close-modal')?.addEventListener('click', closeEditModal);
    document.querySelector('.btn-cancelar-modal')?.addEventListener('click', closeEditModal);
    saveEditBtn?.addEventListener('click', saveEditChanges);
    modalEditar?.addEventListener('click', (e) => {
        if (e.target === modalEditar) closeEditModal();
    });

    // Tab navigation
    function activateTab(tab) {
        if (!tab) return;
        const tabEl = document.getElementById(`tab-${tab}`);
        if (!tabEl) return;
        document.querySelectorAll('.tab-content').forEach((c) => c.classList.remove('active'));
        tabEl.classList.add('active');
        document.querySelectorAll('.nav-btn').forEach((b) => b.classList.remove('active'));
        document.querySelector(`.nav-btn[data-tab="${tab}"]`)?.classList.add('active');
    }

    const initialTab = new URLSearchParams(window.location.search).get('tab');
    if (initialTab) activateTab(initialTab);

    document.querySelectorAll('.nav-btn[data-tab]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
            e.preventDefault();
            const tab = btn.dataset.tab;
            const newUrl = new URL(window.location.href);
            newUrl.searchParams.set('tab', tab);
            window.history.pushState({}, '', newUrl);
            activateTab(tab);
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
