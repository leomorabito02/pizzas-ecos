import { clearChildren, el, formatCurrency, icon } from '../core/dom.js';
import { setButtonLoading, showToast } from './feedback.js';

/**
 * Reusable sale edit modal controller with 1-tap status/payment/delivery chips,
 * tactile quantity steppers, live total calculation, and vendor ownership check.
 */
export function createSaleEditModal({ salesApi, onSaved }) {
    const modal = document.getElementById('modalEditarVenta');
    const titleEl = document.getElementById('modalEditarTitle');
    const subtitleEl = document.getElementById('modalEditarSubtitle');
    const totalEl = document.getElementById('modalEditarTotal');
    const clienteEl = document.getElementById('editarCliente');
    const telEl = document.getElementById('editarTelefono');
    const estadoEl = document.getElementById('editarEstado');
    const pagoEl = document.getElementById('editarPago');
    const entregaEl = document.getElementById('editarEntrega');
    const clientesDropdown = document.getElementById('clientesDropdownEditar');
    const clientesList = document.getElementById('clientesListEditar');
    const productosContainer = document.getElementById('productosEditables');
    const selectNuevo = document.getElementById('nuevoProductoSelect');
    const qtyNuevo = document.getElementById('nuevoProductoCantidad');
    const saveBtn = document.querySelector('.btn-guardar-cambios');

    let ventaEnEdicion = null;
    let productosCatalog = [];
    let activeVendorId = null;
    let isSaving = false;
    let prevBodyOverflow = '';

    function syncChipGroup(inputId, value) {
        const input = document.getElementById(inputId);
        if (input) input.value = value;
        const group = modal?.querySelector(`[data-chip-group="${inputId}"]`);
        if (!group) return;
        group.querySelectorAll('.edit-chip').forEach((btn) => {
            btn.classList.toggle('selected', btn.dataset.value === value);
        });
    }

    function getUnitPrice(item) {
        const prod = productosCatalog.find((p) => p.id === (item.product_id || item.id));
        if (prod && Number.isFinite(Number(prod.precio))) {
            return Number(prod.precio);
        }
        if (Number.isFinite(Number(item.precio)) && Number(item.precio) > 0) {
            return Number(item.precio);
        }
        if (item.cantidad > 0 && Number.isFinite(Number(item.total))) {
            return Number(item.total) / item.cantidad;
        }
        return 0;
    }

    function getItemLabel(item) {
        const prod = productosCatalog.find((p) => p.id === (item.product_id || item.id));
        return prod?.tipo_pizza || item.tipo_pizza || item.tipo || 'Producto';
    }

    function updateLiveTotal() {
        if (!totalEl || !ventaEnEdicion) return;
        const total = (ventaEnEdicion.items || [])
            .filter((item) => !item._eliminar && (item.cantidad || 0) > 0)
            .reduce((sum, item) => sum + getUnitPrice(item) * (item.cantidad || 0), 0);
        totalEl.textContent = formatCurrency(total);
    }

    function renderItems() {
        if (!productosContainer) return;
        clearChildren(productosContainer);

        const items = ventaEnEdicion?.items || [];
        const visible = items.map((item, idx) => ({ item, idx })).filter(({ item }) => !item._eliminar);
        if (visible.length === 0) {
            productosContainer.appendChild(
                el('div', { className: 'edit-empty-items', text: 'No hay productos en este pedido. Agregá al menos uno abajo.' })
            );
            updateLiveTotal();
            return;
        }

        const frag = document.createDocumentFragment();
        visible.forEach(({ item, idx }) => {
            const unitPrice = getUnitPrice(item);
            const qty = Math.max(1, parseInt(item.cantidad, 10) || 1);
            const subtotal = unitPrice * qty;

            frag.appendChild(
                el('div', { className: 'producto-editable-row' }, [
                    el('div', { className: 'producto-editable-info' }, [
                        el('div', { className: 'nombre', text: getItemLabel(item) }),
                        el('div', {
                            className: 'producto-editable-price',
                            text: unitPrice > 0
                                ? `${formatCurrency(unitPrice)} c/u · ${formatCurrency(subtotal)}`
                                : ''
                        })
                    ]),
                    el('div', { className: 'producto-editable-controls' }, [
                        el('div', { className: 'cantidad-controls-modal item-stepper' }, [
                            el('button', {
                                type: 'button',
                                className: 'btn-cantidad-menos-modal',
                                dataset: { stepIndex: idx, delta: -1 },
                                ariaLabel: 'Disminuir cantidad',
                                text: '−'
                            }),
                            el('span', { className: 'item-stepper-value', id: `cant-${idx}`, text: String(qty) }),
                            el('button', {
                                type: 'button',
                                className: 'btn-cantidad-mas-modal',
                                dataset: { stepIndex: idx, delta: 1 },
                                ariaLabel: 'Aumentar cantidad',
                                text: '+'
                            })
                        ]),
                        el('button', {
                            type: 'button',
                            className: 'btn-eliminar-item-modal',
                            dataset: { removeEditIndex: idx },
                            ariaLabel: 'Quitar producto',
                            title: 'Quitar producto'
                        }, [icon('delete_outline', { fontSize: '20px' })])
                    ])
                ])
            );
        });
        productosContainer.appendChild(frag);
        updateLiveTotal();
    }

    function open({ venta, productos = [], clientes = [], vendedorId = null }) {
        if (!venta || !modal) return;
        ventaEnEdicion = JSON.parse(JSON.stringify(venta));
        productosCatalog = productos;
        activeVendorId = vendedorId;

        if (titleEl) titleEl.textContent = `Editar venta #${venta.id}`;
        if (subtitleEl) {
            subtitleEl.textContent = venta.cliente ? `Pedido de ${venta.cliente}` : '';
        }
        if (clienteEl) clienteEl.value = venta.cliente || '';
        if (telEl) telEl.value = venta.telefono_cliente || '';

        syncChipGroup('editarEstado', venta.estado || 'sin_pagar');
        syncChipGroup('editarPago', venta.payment_method || 'efectivo');
        const normalizedDelivery = venta.tipo_entrega === 'delivery' ? 'envio' : (venta.tipo_entrega || 'envio');
        syncChipGroup('editarEntrega', normalizedDelivery);

        if (clientesDropdown && clientesList) {
            clearChildren(clientesList);
            if (clientes.length > 0) {
                const frag = document.createDocumentFragment();
                clientes.forEach((c) => {
                    const nombre = typeof c === 'string' ? c : c.nombre;
                    const telefono = typeof c === 'string' ? '' : (c.telefono ? String(c.telefono) : '');
                    frag.appendChild(
                        el('div', { className: 'cliente-item', dataset: { nombre, telefono } }, [
                            el('span', { className: 'cliente-item-name', text: nombre }),
                            el('span', { className: 'cliente-item-phone', text: telefono || 'Sin teléfono' })
                        ])
                    );
                });
                clientesList.appendChild(frag);
            }
            clientesDropdown.classList.add('hidden');
        }

        if (selectNuevo) {
            clearChildren(selectNuevo);
            selectNuevo.appendChild(el('option', { value: '', text: 'Seleccioná un producto...' }));
            const frag = document.createDocumentFragment();
            productosCatalog.forEach((p) => {
                frag.appendChild(el('option', { value: p.id, text: `${p.tipo_pizza} — ${formatCurrency(p.precio)}` }));
            });
            selectNuevo.appendChild(frag);
        }

        if (qtyNuevo) qtyNuevo.value = '1';
        renderItems();

        prevBodyOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        modal.classList.remove('hidden');
    }

    function close() {
        modal?.classList.add('hidden');
        document.body.style.overflow = prevBodyOverflow;
        ventaEnEdicion = null;
    }

    async function save() {
        if (!ventaEnEdicion || isSaving) return;

        const cliente = (clienteEl?.value || '').trim();
        if (!cliente) {
            showToast('El nombre del cliente no puede estar vacío', 'error');
            clienteEl?.focus();
            return;
        }

        const rawPhone = (telEl?.value || '').replace(/\D/g, '');
        const telefono = rawPhone ? parseInt(rawPhone, 10) || 0 : 0;

        const productosActualizados = [];
        const productosAEliminar = [];

        (ventaEnEdicion.items || []).forEach((item) => {
            if (item._eliminar) {
                if (item.detalle_id) productosAEliminar.push(item.detalle_id);
                return;
            }
            const nuevaCantidad = parseInt(item.cantidad, 10) || 0;
            if (nuevaCantidad > 0) {
                productosActualizados.push({
                    detalle_id: item.detalle_id || null,
                    producto_id: item.product_id || item.id,
                    cantidad: nuevaCantidad
                });
            }
        });

        if (productosActualizados.length === 0) {
            showToast('La venta debe tener al menos un producto', 'warning');
            return;
        }

        const payload = {
            ...(activeVendorId ? { vendedor_id: activeVendorId } : {}),
            ...(ventaEnEdicion.version ? { version: ventaEnEdicion.version } : {}),
            estado: estadoEl?.value || 'sin_pagar',
            payment_method: pagoEl?.value || 'efectivo',
            tipo_entrega: entregaEl?.value || 'envio',
            cliente,
            telefono_cliente: telefono,
            productos: productosActualizados,
            ...(productosAEliminar.length > 0 ? { productos_eliminar: productosAEliminar } : {})
        };

        isSaving = true;
        setButtonLoading(saveBtn, true, 'Guardando...');
        try {
            await salesApi.update(ventaEnEdicion.id, payload);
            showToast('Venta actualizada correctamente', 'success');
            close();
            if (typeof onSaved === 'function') {
                await onSaved();
            }
        } catch (err) {
            if (err.status === 409) {
                showToast('Esta venta fue modificada por otra persona. Actualizando...', 'warning');
                close();
                if (typeof onSaved === 'function') {
                    await onSaved();
                }
            } else {
                showToast(`Error al actualizar: ${err.message}`, 'error');
            }
        } finally {
            isSaving = false;
            setButtonLoading(saveBtn, false);
        }
    }

    // 1-tap chip selector bindings
    modal?.querySelectorAll('[data-chip-group]').forEach((group) => {
        const inputId = group.dataset.chipGroup;
        group.addEventListener('click', (e) => {
            const btn = e.target.closest('.edit-chip');
            if (!btn) return;
            syncChipGroup(inputId, btn.dataset.value || '');
        });
    });

    // Item quantity stepper + remove item bindings
    productosContainer?.addEventListener('click', (e) => {
        const stepBtn = e.target.closest('[data-step-index]');
        if (stepBtn && ventaEnEdicion?.items) {
            const idx = parseInt(stepBtn.dataset.stepIndex, 10);
            const delta = parseInt(stepBtn.dataset.delta, 10);
            const item = ventaEnEdicion.items[idx];
            if (item) {
                const nextQty = (parseInt(item.cantidad, 10) || 1) + delta;
                if (nextQty >= 1 && nextQty <= 100) {
                    item.cantidad = nextQty;
                    renderItems();
                }
            }
            return;
        }

        const removeBtn = e.target.closest('[data-remove-edit-index]');
        if (removeBtn && ventaEnEdicion?.items) {
            const idx = parseInt(removeBtn.dataset.removeEditIndex, 10);
            if (ventaEnEdicion.items[idx]) {
                ventaEnEdicion.items[idx]._eliminar = true;
                renderItems();
            }
        }
    });

    clienteEl?.addEventListener('input', () => {
        const name = clienteEl.value.trim();
        if (subtitleEl) {
            subtitleEl.textContent = name ? `Pedido de ${name}` : '';
        }
        if (clientesList) {
            const lower = name.toLowerCase();
            let hasVisible = false;
            clientesList.querySelectorAll('.cliente-item').forEach((item) => {
                const match = !lower ||
                    (item.dataset.nombre || '').toLowerCase().includes(lower) ||
                    (item.dataset.telefono || '').toLowerCase().includes(lower);
                item.style.display = match ? '' : 'none';
                if (match) hasVisible = true;
            });
            clientesDropdown?.classList.toggle('hidden', !hasVisible);
        }
    });

    clienteEl?.addEventListener('focus', () => {
        if (clientesList && clientesList.children.length > 0) {
            clientesDropdown?.classList.remove('hidden');
        }
    });
    clienteEl?.addEventListener('blur', () => {
        setTimeout(() => clientesDropdown?.classList.add('hidden'), 200);
    });

    clientesList?.addEventListener('click', (e) => {
        const item = e.target.closest('.cliente-item');
        if (!item) return;
        if (clienteEl) clienteEl.value = item.dataset.nombre || '';
        if (telEl) telEl.value = item.dataset.telefono || '';
        if (subtitleEl) subtitleEl.textContent = item.dataset.nombre ? `Pedido de ${item.dataset.nombre}` : '';
        clientesDropdown?.classList.add('hidden');
    });

    document.querySelector('#clientesDropdownEditar .btn-close-dropdown')?.addEventListener('click', (e) => {
        e.preventDefault();
        clientesDropdown?.classList.add('hidden');
    });

    document.getElementById('btnAgregarProducto')?.addEventListener('click', () => {
        if (!ventaEnEdicion) return;
        const prodId = parseInt(selectNuevo?.value, 10);
        const qty = parseInt(qtyNuevo?.value, 10) || 1;
        if (!prodId || qty <= 0) {
            showToast('Seleccioná un producto y una cantidad válida', 'warning');
            return;
        }
        const prod = productosCatalog.find((p) => p.id === prodId);
        if (!prod) return;
        if (!ventaEnEdicion.items) ventaEnEdicion.items = [];

        // If same active product already exists, increment quantity cleanly instead of duplicating row
        const existing = ventaEnEdicion.items.find((it) => !it._eliminar && (it.product_id || it.id) === prod.id);
        if (existing) {
            existing.cantidad = Math.min(100, (parseInt(existing.cantidad, 10) || 0) + qty);
        } else {
            ventaEnEdicion.items.push({
                product_id: prod.id,
                tipo_pizza: prod.tipo_pizza,
                precio: prod.precio,
                cantidad: qty,
                detalle_id: null
            });
        }
        if (selectNuevo) selectNuevo.value = '';
        if (qtyNuevo) qtyNuevo.value = '1';
        renderItems();
    });

    document.getElementById('btnMasProducto')?.addEventListener('click', (e) => {
        e.preventDefault();
        if (qtyNuevo) qtyNuevo.value = String(Math.min(100, (parseInt(qtyNuevo.value, 10) || 1) + 1));
    });
    document.getElementById('btnMenosProducto')?.addEventListener('click', (e) => {
        e.preventDefault();
        if (qtyNuevo && parseInt(qtyNuevo.value, 10) > 1) {
            qtyNuevo.value = String(parseInt(qtyNuevo.value, 10) - 1);
        }
    });

    document.querySelector('.btn-close-modal')?.addEventListener('click', close);
    document.querySelector('.btn-cancelar-modal')?.addEventListener('click', close);
    saveBtn?.addEventListener('click', save);
    modal?.addEventListener('click', (e) => {
        if (e.target === modal) close();
    });
    document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape' && modal && !modal.classList.contains('hidden')) {
            close();
        }
    });

    return { open, close };
}
