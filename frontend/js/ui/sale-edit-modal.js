import { clearChildren, el } from '../core/dom.js';
import { setButtonLoading, showToast } from './feedback.js';

/**
 * Reusable sale edit modal controller (scoped to a vendor via vendedorId ownership check).
 */
export function createSaleEditModal({ salesApi, onSaved }) {
    const modal = document.getElementById('modalEditarVenta');
    const titleEl = document.getElementById('modalEditarTitle');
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

    function renderItems() {
        if (!productosContainer) return;
        clearChildren(productosContainer);

        const items = ventaEnEdicion?.items || [];
        const visible = items.map((item, idx) => ({ item, idx })).filter(({ item }) => !item._eliminar);
        if (visible.length === 0) {
            productosContainer.appendChild(
                el('p', { style: { color: '#999', textAlign: 'center', padding: '20px' }, text: 'Sin productos' })
            );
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
        productosContainer.appendChild(frag);
    }

    function open({ venta, productos = [], clientes = [], vendedorId = null }) {
        if (!venta || !modal) return;
        ventaEnEdicion = JSON.parse(JSON.stringify(venta));
        productosCatalog = productos;
        activeVendorId = vendedorId;

        if (titleEl) titleEl.textContent = `Editar venta #${venta.id}`;
        if (clienteEl) clienteEl.value = venta.cliente || '';
        if (telEl) telEl.value = venta.telefono_cliente || '';
        if (estadoEl) estadoEl.value = venta.estado || 'sin_pagar';
        if (pagoEl) pagoEl.value = venta.payment_method || 'efectivo';
        if (entregaEl) {
            entregaEl.value = venta.tipo_entrega === 'delivery' ? 'envio' : (venta.tipo_entrega || 'envio');
        }

        if (clientesDropdown && clientesList) {
            clearChildren(clientesList);
            if (clientes.length > 0) {
                const frag = document.createDocumentFragment();
                clientes.forEach((c) => {
                    const nombre = typeof c === 'string' ? c : c.nombre;
                    const telefono = typeof c === 'string' ? '' : (c.telefono || '');
                    frag.appendChild(el('div', { className: 'cliente-item', dataset: { nombre, telefono }, text: nombre }));
                });
                clientesList.appendChild(frag);
            }
            clientesDropdown.classList.add('hidden');
        }

        if (selectNuevo) {
            clearChildren(selectNuevo);
            selectNuevo.appendChild(el('option', { value: '', text: 'Selecciona producto para agregar...' }));
            const frag = document.createDocumentFragment();
            productosCatalog.forEach((p) => {
                frag.appendChild(el('option', { value: p.id, text: `${p.tipo_pizza} - $${p.precio}` }));
            });
            selectNuevo.appendChild(frag);
        }

        if (qtyNuevo) qtyNuevo.value = '1';
        renderItems();
        modal.classList.remove('hidden');
    }

    function close() {
        modal?.classList.add('hidden');
        ventaEnEdicion = null;
    }

    async function save() {
        if (!ventaEnEdicion || isSaving) return;

        const cliente = (clienteEl?.value || '').trim();
        if (!cliente) {
            showToast('El cliente no puede estar vacío', 'error');
            return;
        }

        const rawPhone = (telEl?.value || '').replace(/\D/g, '');
        const telefono = rawPhone ? parseInt(rawPhone, 10) || 0 : 0;

        const productosActualizados = [];
        const productosAEliminar = [];

        (ventaEnEdicion.items || []).forEach((item, index) => {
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
            ...(activeVendorId ? { vendedor_id: activeVendorId } : {}),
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
            showToast(`Error al actualizar: ${err.message}`, 'error');
        } finally {
            isSaving = false;
            setButtonLoading(saveBtn, false);
        }
    }

    // Event bindings
    productosContainer?.addEventListener('click', (e) => {
        const btn = e.target.closest('[data-remove-edit-index]');
        if (!btn || !ventaEnEdicion?.items) return;
        const idx = parseInt(btn.dataset.removeEditIndex, 10);
        if (ventaEnEdicion.items[idx]) {
            ventaEnEdicion.items[idx]._eliminar = true;
            renderItems();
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
            showToast('Selecciona un producto y cantidad válida', 'error');
            return;
        }
        const prod = productosCatalog.find((p) => p.id === prodId);
        if (!prod) return;
        if (!ventaEnEdicion.items) ventaEnEdicion.items = [];
        ventaEnEdicion.items.push({
            product_id: prod.id,
            tipo_pizza: prod.tipo_pizza,
            cantidad: qty,
            detalle_id: null
        });
        if (selectNuevo) selectNuevo.value = '';
        if (qtyNuevo) qtyNuevo.value = '1';
        renderItems();
    });

    document.getElementById('btnMasProducto')?.addEventListener('click', (e) => {
        e.preventDefault();
        if (qtyNuevo) qtyNuevo.value = String((parseInt(qtyNuevo.value, 10) || 1) + 1);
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

    return { open, close };
}
