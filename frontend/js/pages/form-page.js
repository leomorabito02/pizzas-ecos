import { createAppContainer } from '../core/container.js';
import { AuthService } from '../core/auth-service.js';
import { clearChildren, debounce, el, formatCurrency, generateIdempotencyKey, icon, preventActiveNavReload, renderClosureBanner } from '../core/dom.js';
import { validateSaleInput } from '../core/validators.js';
import { buildWhatsAppMessage, buildWhatsAppURL, normalizeWhatsAppPhone } from '../core/whatsapp.js';
import { setButtonLoading, showToast } from '../ui/feedback.js';
import { renderPosSkeletons } from '../ui/skeletons.js';
import { openVendorPickerModal, renderActiveVendorBar } from '../ui/vendor-picker.js';

const DRAFT_KEY = 'sale_cart';

function buildClienteDropdownItem(c) {
    const nombre = typeof c === 'string' ? c : c.nombre;
    const telefono = typeof c !== 'string' && c.telefono ? String(c.telefono) : '';
    return el('div', {
        className: 'cliente-item',
        dataset: { nombre, telefono }
    }, [
        el('span', { className: 'cliente-item-name', text: nombre }),
        el('span', {
            className: 'cliente-item-phone',
            text: telefono || 'Sin teléfono'
        })
    ]);
}

export function initFormPage(container = createAppContainer()) {
    const { api, storage, auth, vendorSession } = container;

    const state = {
        datosNegocio: { vendedores: [], productos: [], clientesPorVendedor: {} },
        activeVendor: null,
        productosEnVenta: [],
        lastCreatedSale: null,
        cancelConfirmArmed: false,
        isCancellingSale: false,
        isSubmitting: false,
        pendingIdempotencyKey: null,
        isAdminSession: false,
        salesDisabled: false,
        closureMessage: ''
    };

    const form = document.getElementById('ventaForm');
    const vendedorInput = document.getElementById('vendedor');
    const vendorBarMount = document.getElementById('activeVendorBarMount');
    const clienteInput = document.getElementById('cliente');
    const telefonoInput = document.getElementById('telefono_cliente');
    const clientesDropdown = document.getElementById('clientes-dropdown');
    const clientesList = document.getElementById('clientes-list');
    const posGrid = document.getElementById('posProductsGrid');
    const pedidoItems = document.getElementById('pedidoItems');
    const totalVentaEl = document.getElementById('totalVenta');
    const submitBtn = document.querySelector('.btn-submit');
    const footerUserBadge = document.getElementById('userStatusFooter');
    const modalConfirmacion = document.getElementById('modalConfirmacion');
    const waMessagePreview = document.getElementById('waMessagePreview');
    const waPhoneHint = document.getElementById('waPhoneHint');
    const btnEnviarWhatsapp = document.getElementById('btnEnviarWhatsapp');
    const btnCerrarModal = document.getElementById('btnCerrarModal');
    const btnCancelarVenta = document.getElementById('btnCancelarVentaConfirm');
    const btnCancelarLabel = btnCancelarVenta?.querySelector('.btn-cancel-sale-label');

    function resetCancelButton() {
        state.cancelConfirmArmed = false;
        state.isCancellingSale = false;
        if (btnCancelarVenta) {
            btnCancelarVenta.disabled = false;
            btnCancelarVenta.classList.remove('is-confirming');
        }
        if (btnCancelarLabel) {
            btnCancelarLabel.textContent = 'Cancelar venta';
        }
    }

    function closeConfirmationModal() {
        modalConfirmacion?.classList.add('hidden');
        state.lastCreatedSale = null;
        resetCancelButton();
    }

    function openConfirmationModal({ saleId, cliente, items, total, paymentMethod, tipoEntrega, estado, telefono }) {
        if (!modalConfirmacion) return;
        state.lastCreatedSale = {
            id: saleId,
            paymentMethod,
            tipoEntrega
        };
        resetCancelButton();
        if (btnCancelarVenta) {
            btnCancelarVenta.classList.toggle('hidden', !saleId);
        }

        const cfg = state.datosNegocio.config || {};
        const message = buildWhatsAppMessage({
            cliente,
            items,
            total,
            paymentMethod,
            tipoEntrega,
            estado,
            fechaEntrega: cfg.fecha_entrega,
            lugarRetiro: cfg.lugar_retiro
        });
        const waUrl = buildWhatsAppURL({ phone: telefono, message });
        const normalized = normalizeWhatsAppPhone(telefono);

        if (waMessagePreview) waMessagePreview.textContent = message;
        if (btnEnviarWhatsapp) btnEnviarWhatsapp.setAttribute('href', waUrl);
        if (waPhoneHint) {
            waPhoneHint.textContent = normalized
                ? `Se abrirá WhatsApp para +${normalized}.`
                : 'No cargaste teléfono: WhatsApp te permitirá elegir el contacto manualmente.';
        }

        modalConfirmacion.classList.remove('hidden');
    }

    btnCancelarVenta?.addEventListener('click', async () => {
        if (!state.lastCreatedSale?.id || state.isCancellingSale) return;

        if (!state.cancelConfirmArmed) {
            state.cancelConfirmArmed = true;
            btnCancelarVenta.classList.add('is-confirming');
            if (btnCancelarLabel) {
                btnCancelarLabel.textContent = '¿Confirmar cancelación? Tocá de nuevo';
            }
            return;
        }

        state.isCancellingSale = true;
        btnCancelarVenta.disabled = true;
        if (btnCancelarLabel) btnCancelarLabel.textContent = 'Cancelando...';

        try {
            await api.sales.update(state.lastCreatedSale.id, {
                ...(state.activeVendor?.id ? { vendedor_id: state.activeVendor.id } : {}),
                estado: 'cancelada',
                payment_method: state.lastCreatedSale.paymentMethod,
                tipo_entrega: state.lastCreatedSale.tipoEntrega
            });
            showToast('Venta cancelada correctamente', 'info');
            closeConfirmationModal();
        } catch (err) {
            showToast(err.message || 'Error al cancelar la venta', 'error');
            resetCancelButton();
        }
    });

    btnCerrarModal?.addEventListener('click', closeConfirmationModal);
    modalConfirmacion?.addEventListener('click', (e) => {
        if (e.target === modalConfirmacion) closeConfirmationModal();
    });

    function saveDraft() {
        storage.setDraft(DRAFT_KEY, state.productosEnVenta);
    }

    function restoreDraft(productos) {
        const saved = storage.getDraft(DRAFT_KEY, []);
        if (!Array.isArray(saved) || saved.length === 0) return;

        const validItems = [];
        for (const item of saved) {
            const prod = productos.find((p) => p.id === item.producto_id);
            const qty = Number.parseInt(item.cantidad, 10);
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
            pedidoItems.appendChild(
                el('div', { className: 'pedido-vacio' }, [
                    icon('shopping_cart', { fontSize: '28px', opacity: '0.45' }),
                    el('span', { text: 'Agregá productos desde el catálogo de arriba' })
                ])
            );
            return;
        }

        const frag = document.createDocumentFragment();
        let totalUnits = 0;
        let totalAmount = 0;

        state.productosEnVenta.forEach((p, index) => {
            totalUnits += p.cantidad;
            totalAmount += p.total;
            frag.appendChild(
                el('div', { className: 'pedido-item' }, [
                    el('div', { className: 'pedido-item-info' }, [
                        el('span', { className: 'pedido-item-name', text: p.nombre }),
                        el('span', { className: 'pedido-item-cantidad', text: `${formatCurrency(p.precio)} c/u` })
                    ]),
                    el('div', { className: 'pedido-item-right' }, [
                        el('div', { className: 'pedido-stepper' }, [
                            el('button', {
                                type: 'button',
                                className: 'pedido-stepper-btn',
                                dataset: { cartProductId: p.producto_id, delta: -1 },
                                ariaLabel: 'Disminuir cantidad',
                                text: '−'
                            }),
                            el('span', { className: 'pedido-stepper-qty', text: String(p.cantidad) }),
                            el('button', {
                                type: 'button',
                                className: 'pedido-stepper-btn',
                                dataset: { cartProductId: p.producto_id, delta: 1 },
                                ariaLabel: 'Aumentar cantidad',
                                text: '+'
                            })
                        ]),
                        el('span', { className: 'pedido-item-price', text: formatCurrency(p.total) }),
                        el('button', {
                            type: 'button',
                            className: 'btn-remove-pedido-icon',
                            dataset: { removeIndex: index },
                            ariaLabel: `Quitar ${p.nombre}`,
                            title: 'Quitar'
                        }, [icon('delete_outline', { fontSize: '18px' })])
                    ])
                ])
            );
        });

        frag.appendChild(
            el('div', { className: 'pedido-footer-summary' }, [
                el('span', {
                    className: 'pedido-footer-count',
                    text: `${totalUnits} ${totalUnits === 1 ? 'unidad' : 'unidades'}`
                }),
                el('div', { className: 'pedido-footer-right' }, [
                    el('button', {
                        type: 'button',
                        className: 'btn-clear-pedido',
                        dataset: { clearCart: 'true' },
                        text: 'Vaciar'
                    }),
                    el('strong', { className: 'pedido-footer-total', text: formatCurrency(totalAmount) })
                ])
            ])
        );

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
                el('div', { className: `pos-product-card${qty > 0 ? ' has-qty' : ''}`, dataset: { productCardId: p.id } }, [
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
        const current = state.productosEnVenta.find((item) => item.producto_id === productoId);
        const newQty = current ? current.cantidad : 0;
        if (qtyEl) {
            qtyEl.textContent = String(newQty);
        }
        const cardEl = posGrid?.querySelector(`[data-product-card-id="${productoId}"]`);
        if (cardEl) {
            cardEl.classList.toggle('has-qty', newQty > 0);
        }

        state.pendingIdempotencyKey = null;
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
            posGrid?.querySelector(`[data-product-card-id="${removed.producto_id}"]`)?.classList.remove('has-qty');
        }
        state.pendingIdempotencyKey = null;
        saveDraft();
        updateTotal();
        renderPedido();
    }

    function renderClientesDropdown(vendedorNombre, show = false) {
        if (!clientesDropdown || !clientesList) return;
        clearChildren(clientesList);

        const clientes = state.datosNegocio.clientesPorVendedor?.[vendedorNombre] || [];
        if (!vendedorNombre || clientes.length === 0) {
            clientesDropdown.classList.add('hidden');
            return;
        }

        const frag = document.createDocumentFragment();
        clientes.forEach((c) => frag.appendChild(buildClienteDropdownItem(c)));
        clientesList.appendChild(frag);
        if (show) {
            clientesDropdown.classList.remove('hidden');
        }
    }

    function applyActiveVendor(vendor) {
        state.activeVendor = vendor;
        if (vendedorInput) {
            vendedorInput.value = vendor?.nombre || '';
        }
        renderActiveVendorBar(vendorBarMount, vendor, () => handleSwitchVendor(true));
        renderClientesDropdown(vendor?.nombre || '', false);
    }

    async function handleSwitchVendor(allowCancel = true) {
        const vendedores = state.datosNegocio.vendedores || [];
        if (vendedores.length === 0) return;

        const chosen = await openVendorPickerModal({
            vendedores,
            currentVendorId: state.activeVendor?.id || null,
            allowCancel
        });
        if (!chosen) return;

        const saved = vendorSession.setSelectedVendor(chosen);
        applyActiveVendor(saved);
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
        modifyQuantity(Number.parseInt(btn.dataset.id, 10), Number.parseInt(btn.dataset.delta, 10));
    });

    // Event delegation on order summary (steppers, remove item, clear cart)
    pedidoItems?.addEventListener('click', (e) => {
        const stepBtn = e.target.closest('[data-cart-product-id]');
        if (stepBtn) {
            e.preventDefault();
            modifyQuantity(Number.parseInt(stepBtn.dataset.cartProductId, 10), Number.parseInt(stepBtn.dataset.delta, 10));
            return;
        }
        const clearBtn = e.target.closest('[data-clear-cart]');
        if (clearBtn) {
            e.preventDefault();
            state.productosEnVenta.forEach((item) => {
                const qtyEl = document.getElementById(`qty-${item.producto_id}`);
                if (qtyEl) qtyEl.textContent = '0';
                posGrid?.querySelector(`[data-product-card-id="${item.producto_id}"]`)?.classList.remove('has-qty');
            });
            state.productosEnVenta = [];
            saveDraft();
            updateTotal();
            renderPedido();
            return;
        }
        const btn = e.target.closest('[data-remove-index]');
        if (!btn) return;
        e.preventDefault();
        removeItemAt(Number.parseInt(btn.dataset.removeIndex, 10));
    });

    // Event delegation on customer suggestions
    clientesList?.addEventListener('click', (e) => {
        const item = e.target.closest('.cliente-item');
        if (!item) return;
        if (clienteInput) clienteInput.value = item.dataset.nombre || '';
        if (telefonoInput) telefonoInput.value = item.dataset.telefono || '';
        clientesDropdown?.classList.add('hidden');
    });

    document.querySelector('.btn-close-dropdown')?.addEventListener('click', (e) => {
        e.preventDefault();
        clientesDropdown?.classList.add('hidden');
    });

    const filterClientes = debounce((term) => {
        if (!clientesList) return;
        const lower = term.trim().toLowerCase();
        let hasVisible = false;
        clientesList.querySelectorAll('.cliente-item').forEach((item) => {
            const match = !lower ||
                (item.dataset.nombre || '').toLowerCase().includes(lower) ||
                (item.dataset.telefono || '').toLowerCase().includes(lower);
            item.style.display = match ? '' : 'none';
            if (match) hasVisible = true;
        });
        if (vendedorInput?.value && hasVisible) {
            clientesDropdown?.classList.remove('hidden');
        } else {
            clientesDropdown?.classList.add('hidden');
        }
    }, 180);

    clienteInput?.addEventListener('focus', () => {
        if (vendedorInput?.value && clientesList?.children.length > 0) {
            clientesDropdown?.classList.remove('hidden');
        }
    });
    clienteInput?.addEventListener('input', (e) => filterClientes(e.target.value));
    clienteInput?.addEventListener('blur', () => {
        setTimeout(() => clientesDropdown?.classList.add('hidden'), 200);
    });

    setupChips('chips-pago', 'payment_method');
    setupChips('chips-estado', 'estado');

    function applySalesAvailability(cfg = {}, user = null) {
        const enabled = cfg.ventas_habilitadas !== false;
        const isAdmin = Boolean(user && AuthService.isAdminRole(user.rol));
        const customMsg = (cfg.mensaje_cierre || '').trim();
        const fallbackMsg = 'La carga de nuevas ventas se encuentra temporalmente deshabilitada.';

        state.isAdminSession = isAdmin;
        state.salesDisabled = !enabled && !isAdmin;
        state.closureMessage = customMsg || fallbackMsg;

        if (submitBtn) {
            submitBtn.disabled = state.salesDisabled;
        }

        if (!enabled) {
            renderClosureBanner(form, {
                visible: true,
                isAdminBypass: isAdmin,
                title: isAdmin
                    ? 'Carga de ventas pausada para vendedores'
                    : 'Carga de ventas temporalmente pausada',
                message: isAdmin
                    ? 'Podés seguir registrando ventas porque tenés una sesión de administrador activa.'
                    : state.closureMessage
            });
        } else {
            renderClosureBanner(form, { visible: false });
        }
    }

    function resetSaleFormAfterCreate() {
        storage.clearDraft(DRAFT_KEY);
        state.productosEnVenta = [];
        form.reset();
        applyActiveVendor(state.activeVendor);
        document.querySelectorAll('.pos-product-qty').forEach((node) => { node.textContent = '0'; });
        document.querySelectorAll('.pos-product-card.has-qty').forEach((node) => node.classList.remove('has-qty'));
        document.querySelectorAll('.chip-btn').forEach((btn) => btn.classList.remove('selected'));
        updateTotal();
        renderPedido();
    }

    function readSaleFormInputs() {
        const rawPhone = (telefonoInput?.value || '').replace(/\D/g, '');
        return {
            vendedor: state.activeVendor.nombre,
            cliente: (clienteInput?.value || '').trim(),
            paymentMethod: document.getElementById('payment_method')?.value || '',
            estado: document.getElementById('estado')?.value || '',
            tipoEntrega: document.querySelector('input[name="tipo_entrega"]:checked')?.value || '',
            telefono: rawPhone ? Number.parseInt(rawPhone, 10) || 0 : 0
        };
    }

    async function handleSaleSubmit(e) {
        e.preventDefault();
        if (state.isSubmitting) return;
        if (state.salesDisabled) {
            showToast(state.closureMessage, 'warning');
            return;
        }

        if (!state.activeVendor) {
            await handleSwitchVendor(false);
            if (!state.activeVendor) return;
        }

        const inputs = readSaleFormInputs();
        const validationErr = validateSaleInput({
            ...inputs,
            items: state.productosEnVenta
        });
        if (validationErr) {
            showToast(validationErr, 'warning');
            return;
        }

        const payload = {
            vendedor: inputs.vendedor,
            cliente: inputs.cliente,
            telefono_cliente: inputs.telefono,
            items: state.productosEnVenta.map((p) => ({
                tipo: 'producto',
                product_id: p.producto_id,
                cantidad: p.cantidad,
                precio: p.precio,
                total: p.total
            })),
            payment_method: inputs.paymentMethod,
            estado: inputs.estado,
            tipo_entrega: inputs.tipoEntrega
        };

        state.isSubmitting = true;
        if (!state.pendingIdempotencyKey) {
            state.pendingIdempotencyKey = generateIdempotencyKey();
        }
        setButtonLoading(submitBtn, true);

        try {
            const createResp = await api.sales.create(payload, { idempotencyKey: state.pendingIdempotencyKey });
            state.pendingIdempotencyKey = null;
            const createdSaleId = createResp?.data?.id || createResp?.id || null;
            showToast('Venta registrada exitosamente', 'success');

            const soldItems = state.productosEnVenta.map((p) => ({ ...p }));
            const soldTotal = soldItems.reduce((sum, p) => sum + p.total, 0);

            openConfirmationModal({
                saleId: createdSaleId,
                cliente: inputs.cliente,
                items: soldItems,
                total: soldTotal,
                paymentMethod: inputs.paymentMethod,
                tipoEntrega: inputs.tipoEntrega,
                estado: inputs.estado,
                telefono: inputs.telefono
            });

            resetSaleFormAfterCreate();
            api.sales.getByVendor({ vendedorId: state.activeVendor.id, limit: 10, page: 1, bypassCache: true }).catch(() => {});
        } catch (err) {
            if (err.status === 403) {
                applySalesAvailability({
                    ...state.datosNegocio.config,
                    ventas_habilitadas: false,
                    mensaje_cierre: err.message
                }, null);
            }
            showToast(err.message || 'Error al guardar la venta', 'error');
        } finally {
            state.isSubmitting = false;
            setButtonLoading(submitBtn, false);
            if (submitBtn && state.salesDisabled) {
                submitBtn.disabled = true;
            }
        }
    }

    form?.addEventListener('submit', handleSaleSubmit);

    async function loadInitialData() {
        renderPosSkeletons(posGrid, 6);
        try {
            const [resp, currentUser] = await Promise.all([
                api.data.getInitialData({ bypassCache: true }),
                footerUserBadge ? auth.syncFooterStatus(footerUserBadge) : auth.fetchCurrentUser()
            ]);
            state.datosNegocio = resp?.data || resp || { vendedores: [], productos: [], clientesPorVendedor: {} };
            applySalesAvailability(state.datosNegocio.config || {}, currentUser);

            const vendedores = state.datosNegocio.vendedores || [];
            let active = vendorSession.resolveAgainstCatalog(vendedores);
            if (!active && vendedores.length > 0) {
                const chosen = await openVendorPickerModal({ vendedores, allowCancel: false });
                active = vendorSession.setSelectedVendor(chosen);
            }
            applyActiveVendor(active);

            restoreDraft(state.datosNegocio.productos || []);
            renderProductosGrid();
            updateTotal();
            renderPedido();
        } catch (err) {
            showToast(`Error cargando datos iniciales: ${err.message}`, 'error');
            if (posGrid) {
                clearChildren(posGrid);
                posGrid.appendChild(el('div', { className: 'loader-pos', text: 'No se pudieron cargar los productos' }));
            }
        }
    }

    preventActiveNavReload();
    void loadInitialData();

    return { state, loadInitialData, modifyQuantity };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initFormPage());
}
