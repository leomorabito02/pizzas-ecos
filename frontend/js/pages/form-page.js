import { createAppContainer } from '../core/container.js';
import { clearChildren, debounce, el, formatCurrency, preventActiveNavReload } from '../core/dom.js';
import { validateSaleInput } from '../core/validators.js';
import { setButtonLoading, showToast } from '../ui/feedback.js';
import { renderPosSkeletons } from '../ui/skeletons.js';

const DRAFT_KEY = 'sale_cart';
const PREF_LAST_VENDOR = 'lastVendor';

export function initFormPage(container = createAppContainer()) {
    const { api, storage, auth } = container;

    const state = {
        datosNegocio: { vendedores: [], productos: [], clientesPorVendedor: {} },
        productosEnVenta: [],
        isSubmitting: false
    };

    const form = document.getElementById('ventaForm');
    const vendedorSelect = document.getElementById('vendedor');
    const vendedorLoader = document.getElementById('vendedor-loader');
    const clienteInput = document.getElementById('cliente');
    const telefonoInput = document.getElementById('telefono_cliente');
    const clientesDropdown = document.getElementById('clientes-dropdown');
    const clientesList = document.getElementById('clientes-list');
    const posGrid = document.getElementById('posProductsGrid');
    const pedidoItems = document.getElementById('pedidoItems');
    const totalVentaEl = document.getElementById('totalVenta');
    const submitBtn = document.querySelector('.btn-submit');
    const footerUserBadge = document.getElementById('userStatusFooter');

    function saveDraft() {
        storage.setDraft(DRAFT_KEY, state.productosEnVenta);
    }

    function restoreDraft(productos) {
        const saved = storage.getDraft(DRAFT_KEY, []);
        if (!Array.isArray(saved) || saved.length === 0) return;

        const validItems = [];
        for (const item of saved) {
            const prod = productos.find((p) => p.id === item.producto_id);
            const qty = parseInt(item.cantidad, 10);
            if (prod && qty > 0) {
                validItems.push({
                    producto_id: prod.id,
                    nombre: prod.tipo_pizza,
                    cantidad: qty,
                    precio: prod.precio,
                    total: qty * prod.precio
                });
            }
        }
        state.productosEnVenta = validItems;
    }

    function updateTotal() {
        const total = state.productosEnVenta.reduce((sum, p) => sum + p.total, 0);
        if (totalVentaEl) {
            totalVentaEl.textContent = formatCurrency(total);
        }
    }

    function renderPedido() {
        if (!pedidoItems) return;
        clearChildren(pedidoItems);

        if (state.productosEnVenta.length === 0) {
            pedidoItems.appendChild(el('div', { className: 'pedido-vacio', text: 'Agrega productos a tu pedido' }));
            return;
        }

        const frag = document.createDocumentFragment();
        state.productosEnVenta.forEach((p, index) => {
            frag.appendChild(
                el('div', { className: 'pedido-item' }, [
                    el('div', { className: 'item-info' }, [
                        el('strong', { text: p.nombre }),
                        el('span', { text: `${p.cantidad} x ${formatCurrency(p.precio)}` })
                    ]),
                    el('div', { className: 'item-total' }, [
                        el('strong', { text: formatCurrency(p.total) }),
                        el('button', {
                            type: 'button',
                            className: 'btn-remove-pedido-text',
                            dataset: { removeIndex: index },
                            text: '✕ Quitar'
                        })
                    ])
                ])
            );
        });
        pedidoItems.appendChild(frag);
    }

    function renderProductosGrid() {
        if (!posGrid) return;
        clearChildren(posGrid);

        const prods = state.datosNegocio.productos || [];
        if (prods.length === 0) {
            posGrid.appendChild(el('div', { className: 'loader-pos', text: 'No hay productos disponibles' }));
            return;
        }

        const frag = document.createDocumentFragment();
        prods.forEach((p) => {
            const existing = state.productosEnVenta.find((item) => item.producto_id === p.id);
            const qty = existing ? existing.cantidad : 0;

            frag.appendChild(
                el('div', { className: 'pos-product-card' }, [
                    el('div', { className: 'pos-product-name', text: p.tipo_pizza }),
                    el('div', { className: 'pos-product-price', text: formatCurrency(p.precio) }),
                    el('div', { className: 'pos-product-controls' }, [
                        el('button', {
                            type: 'button',
                            className: 'pos-btn-control btn-minus',
                            dataset: { id: p.id, delta: -1 },
                            text: '-'
                        }),
                        el('span', { className: 'pos-product-qty', id: `qty-${p.id}`, text: String(qty) }),
                        el('button', {
                            type: 'button',
                            className: 'pos-btn-control btn-plus',
                            dataset: { id: p.id, delta: 1 },
                            text: '+'
                        })
                    ])
                ])
            );
        });
        posGrid.appendChild(frag);
    }

    function modifyQuantity(productoId, delta) {
        const prod = (state.datosNegocio.productos || []).find((p) => p.id === productoId);
        if (!prod) return;

        const idx = state.productosEnVenta.findIndex((item) => item.producto_id === productoId);
        if (idx > -1) {
            state.productosEnVenta[idx].cantidad += delta;
            if (state.productosEnVenta[idx].cantidad <= 0) {
                state.productosEnVenta.splice(idx, 1);
            } else {
                state.productosEnVenta[idx].total = state.productosEnVenta[idx].cantidad * prod.precio;
            }
        } else if (delta > 0) {
            state.productosEnVenta.push({
                producto_id: prod.id,
                nombre: prod.tipo_pizza,
                cantidad: delta,
                precio: prod.precio,
                total: delta * prod.precio
            });
        }

        const qtyEl = document.getElementById(`qty-${productoId}`);
        if (qtyEl) {
            const current = state.productosEnVenta.find((item) => item.producto_id === productoId);
            qtyEl.textContent = String(current ? current.cantidad : 0);
        }

        saveDraft();
        updateTotal();
        renderPedido();
    }

    function removeItemAt(index) {
        const removed = state.productosEnVenta[index];
        state.productosEnVenta.splice(index, 1);
        if (removed) {
            const qtyEl = document.getElementById(`qty-${removed.producto_id}`);
            if (qtyEl) qtyEl.textContent = '0';
        }
        saveDraft();
        updateTotal();
        renderPedido();
    }

    function renderVendedoresSelect() {
        if (!vendedorSelect) return;
        clearChildren(vendedorSelect);
        vendedorSelect.appendChild(el('option', { value: '', text: 'Selecciona un vendedor' }));

        const vends = state.datosNegocio.vendedores || Object.keys(state.datosNegocio.clientesPorVendedor || {});
        const frag = document.createDocumentFragment();
        vends.forEach((v) => {
            const nombre = typeof v === 'string' ? v : (v.nombre || '');
            if (nombre) {
                frag.appendChild(el('option', { value: nombre, text: nombre }));
            }
        });
        vendedorSelect.appendChild(frag);

        const lastVendor = storage.getPreference(PREF_LAST_VENDOR, '');
        if (lastVendor) {
            vendedorSelect.value = lastVendor;
            if (vendedorSelect.value === lastVendor) {
                renderClientesDropdown(lastVendor, false);
            }
        }

        if (vendedorLoader) vendedorLoader.classList.add('hidden');
    }

    function renderClientesDropdown(vendedorNombre, show = true) {
        if (!clientesDropdown || !clientesList) return;
        clearChildren(clientesList);

        const clientes = (state.datosNegocio.clientesPorVendedor && state.datosNegocio.clientesPorVendedor[vendedorNombre]) || [];
        if (!vendedorNombre || clientes.length === 0) {
            clientesDropdown.classList.add('hidden');
            return;
        }

        const frag = document.createDocumentFragment();
        clientes.forEach((c) => {
            const nombre = typeof c === 'string' ? c : c.nombre;
            const telefono = typeof c === 'string' ? '' : (c.telefono || '');
            frag.appendChild(
                el('div', {
                    className: 'cliente-item',
                    dataset: { nombre, telefono },
                    text: nombre
                })
            );
        });
        clientesList.appendChild(frag);
        if (show) {
            clientesDropdown.classList.remove('hidden');
        }
    }

    function setupChips(containerId, inputId) {
        const chipsContainer = document.getElementById(containerId);
        const hiddenInput = document.getElementById(inputId);
        if (!chipsContainer || !hiddenInput) return;

        chipsContainer.addEventListener('click', (e) => {
            const btn = e.target.closest('.chip-btn');
            if (!btn) return;
            chipsContainer.querySelectorAll('.chip-btn').forEach((b) => b.classList.remove('selected'));
            btn.classList.add('selected');
            hiddenInput.value = btn.dataset.value || '';
        });
    }

    // Event delegation on POS grid
    posGrid?.addEventListener('click', (e) => {
        const btn = e.target.closest('.pos-btn-control');
        if (!btn) return;
        e.preventDefault();
        modifyQuantity(parseInt(btn.dataset.id, 10), parseInt(btn.dataset.delta, 10));
    });

    // Event delegation on order summary
    pedidoItems?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-remove-index]');
        if (!btn) return;
        e.preventDefault();
        removeItemAt(parseInt(btn.dataset.removeIndex, 10));
    });

    // Event delegation on customer suggestions
    clientesList?.addEventListener('click', (e) => {
        const item = e.target.closest('.cliente-item');
        if (!item) return;
        if (clienteInput) clienteInput.value = item.dataset.nombre || '';
        if (telefonoInput) telefonoInput.value = item.dataset.telefono || '';
        clientesDropdown?.classList.add('hidden');
    });

    vendedorSelect?.addEventListener('change', (e) => {
        const val = e.target.value;
        if (val) storage.setPreference(PREF_LAST_VENDOR, val);
        renderClientesDropdown(val, true);
    });

    document.querySelector('.btn-close-dropdown')?.addEventListener('click', (e) => {
        e.preventDefault();
        clientesDropdown?.classList.add('hidden');
    });

    const filterClientes = debounce((term) => {
        if (!clientesList) return;
        const lower = term.toLowerCase();
        let hasVisible = false;
        clientesList.querySelectorAll('.cliente-item').forEach((item) => {
            const match = item.textContent.toLowerCase().includes(lower);
            item.style.display = match ? 'block' : 'none';
            if (match) hasVisible = true;
        });
        if (vendedorSelect?.value && hasVisible) {
            clientesDropdown?.classList.remove('hidden');
        } else {
            clientesDropdown?.classList.add('hidden');
        }
    }, 180);

    clienteInput?.addEventListener('focus', () => {
        if (vendedorSelect?.value && clientesList?.children.length > 0) {
            clientesDropdown?.classList.remove('hidden');
        }
    });
    clienteInput?.addEventListener('input', (e) => filterClientes(e.target.value));
    clienteInput?.addEventListener('blur', () => {
        setTimeout(() => clientesDropdown?.classList.add('hidden'), 200);
    });

    setupChips('chips-pago', 'payment_method');
    setupChips('chips-estado', 'estado');

    form?.addEventListener('submit', async (e) => {
        e.preventDefault();
        if (state.isSubmitting) return;

        const vendedor = (vendedorSelect?.value || '').trim();
        const cliente = (clienteInput?.value || '').trim();
        const paymentMethod = document.getElementById('payment_method')?.value || '';
        const estado = document.getElementById('estado')?.value || '';
        const tipoEntrega = document.querySelector('input[name="tipo_entrega"]:checked')?.value || '';
        const rawPhone = (telefonoInput?.value || '').replace(/\D/g, '');
        const telefono = rawPhone ? parseInt(rawPhone, 10) || 0 : 0;

        const validationErr = validateSaleInput({
            vendedor,
            cliente,
            telefono,
            items: state.productosEnVenta,
            paymentMethod,
            estado,
            tipoEntrega
        });
        if (validationErr) {
            showToast(validationErr, 'warning');
            return;
        }

        const payload = {
            vendedor,
            cliente,
            telefono_cliente: telefono,
            items: state.productosEnVenta.map((p) => ({
                tipo: 'producto',
                product_id: p.producto_id,
                cantidad: p.cantidad,
                precio: p.precio,
                total: p.total
            })),
            payment_method: paymentMethod,
            estado,
            tipo_entrega: tipoEntrega
        };

        state.isSubmitting = true;
        setButtonLoading(submitBtn, true);

        try {
            await api.sales.create(payload);
            showToast('Venta registrada exitosamente', 'success');

            storage.clearDraft(DRAFT_KEY);
            state.productosEnVenta = [];
            form.reset();

            const lastVendor = storage.getPreference(PREF_LAST_VENDOR, '');
            if (lastVendor && vendedorSelect) {
                vendedorSelect.value = lastVendor;
                renderClientesDropdown(lastVendor, false);
            }

            document.querySelectorAll('.pos-product-qty').forEach((node) => { node.textContent = '0'; });
            document.querySelectorAll('.chip-btn').forEach((btn) => btn.classList.remove('selected'));
            updateTotal();
            renderPedido();

            // Warm statistics cache in background
            api.sales.getStatistics({ limit: 10, page: 1, bypassCache: true }).catch(() => {});
        } catch (err) {
            showToast(err.message || 'Error al guardar la venta', 'error');
        } finally {
            state.isSubmitting = false;
            setButtonLoading(submitBtn, false);
        }
    });

    async function loadInitialData() {
        renderPosSkeletons(posGrid, 6);
        try {
            const resp = await api.data.getInitialData();
            state.datosNegocio = resp?.data || resp || { vendedores: [], productos: [], clientesPorVendedor: {} };
            restoreDraft(state.datosNegocio.productos || []);
            renderVendedoresSelect();
            renderProductosGrid();
            updateTotal();
            renderPedido();

            // Background prefetch of statistics
            api.sales.getStatistics({ limit: 10, page: 1 }).catch(() => {});
        } catch (err) {
            showToast(`Error cargando datos iniciales: ${err.message}`, 'error');
            if (posGrid) {
                clearChildren(posGrid);
                posGrid.appendChild(el('div', { className: 'loader-pos', text: 'No se pudieron cargar los productos' }));
            }
        }
    }

    preventActiveNavReload();
    auth.syncFooterStatus(footerUserBadge);
    loadInitialData();

    return { state, loadInitialData, modifyQuantity };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initFormPage());
}
