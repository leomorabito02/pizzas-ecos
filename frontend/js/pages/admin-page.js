import { createAppContainer } from '../core/container.js';
import { clearChildren, el, formatEstado, icon, preventActiveNavReload } from '../core/dom.js';
import { validateProductInput, validateUserInput, validateVendorInput } from '../core/validators.js';
import { buildWhatsAppMessage } from '../core/whatsapp.js';
import { renderTableBlockSkeleton } from '../ui/skeletons.js';

export function initAdminPage(container = createAppContainer()) {
    const { api, auth } = container;

    const state = {
        currentUser: null,
        usuariosCache: [],
        productosCache: [],
        auditLogs: [],
        auditPage: 1,
        auditLimit: 20,
        productIdToDelete: null,
        vendedorIdToDelete: null,
        usersListenersBound: false
    };

    function isSuperAdmin() {
        return state.currentUser?.rol === 'superadmin';
    }

    const adminRoot = document.querySelector('.admin-container');
    const sidebar = document.querySelector('.sidebar');
    const sidebarOverlay = document.getElementById('sidebarOverlay');
    const logoutModal = document.getElementById('logoutModal');
    const deleteProductModal = document.getElementById('deleteProductModal');
    const deleteVendedorModal = document.getElementById('deleteVendedorModal');

    function showSuccess(message) {
        const msg = document.getElementById('successMessage');
        if (!msg) return;
        msg.textContent = message;
        msg.classList.add('show');
        setTimeout(() => msg.classList.remove('show'), 3000);
    }

    function showError(message) {
        const msg = document.getElementById('errorMessage');
        if (!msg) return;
        msg.textContent = message;
        msg.classList.add('show');
        setTimeout(() => msg.classList.remove('show'), 3500);
    }

    function closeSidebar() {
        sidebar?.classList.remove('open');
        sidebarOverlay?.classList.remove('open');
    }

    function toggleSidebar() {
        sidebar?.classList.toggle('open');
        sidebarOverlay?.classList.toggle('open');
    }

    function showSection(section) {
        if ((section === 'usuarios' || section === 'auditoria') && !isSuperAdmin()) {
            showError('Solo un Superadmin puede acceder a esta sección');
            return;
        }
        document.querySelectorAll('.content-section').forEach((s) => s.classList.remove('active'));
        document.getElementById(section)?.classList.add('active');

        const titles = {
            dashboard: 'Dashboard',
            productos: 'Gestión de Productos',
            vendedores: 'Gestión de Vendedores',
            donaciones: 'Gestión de Donaciones',
            usuarios: 'Gestión de Usuarios',
            auditoria: 'Auditoría y Logs',
            configuracion: 'Configuración de Entrega'
        };
        const titleEl = document.getElementById('sectionTitle');
        if (titleEl) titleEl.textContent = titles[section] || 'Dashboard';

        if (section === 'productos') loadProductos();
        if (section === 'vendedores') loadVendedores();
        if (section === 'donaciones') loadDonaciones();
        if (section === 'usuarios') loadUsuarios();
        if (section === 'auditoria') loadAuditLogs();
        if (section === 'configuracion') loadEventConfig();
    }

    function updateConfigPreviews() {
        const fechaEntrega = document.getElementById('configFechaEntrega')?.value || '';
        const lugarRetiro = document.getElementById('configLugarRetiro')?.value || '';
        const retiroEl = document.getElementById('previewConfigRetiro');
        const deliveryEl = document.getElementById('previewConfigDelivery');
        const sampleOrder = {
            cliente: 'María',
            items: [{ nombre: 'Producto ejemplo', cantidad: 2, total: 10000 }],
            total: 10000,
            paymentMethod: 'efectivo',
            estado: 'sin_pagar',
            fechaEntrega,
            lugarRetiro
        };
        if (retiroEl) {
            retiroEl.textContent = buildWhatsAppMessage({ ...sampleOrder, tipoEntrega: 'retiro' });
        }
        if (deliveryEl) {
            deliveryEl.textContent = buildWhatsAppMessage({ ...sampleOrder, tipoEntrega: 'delivery' });
        }
    }

    function syncToggleBadge(badgeId, isEnabled) {
        const badge = document.getElementById(badgeId);
        if (!badge) return;
        badge.textContent = isEnabled ? 'Activa' : 'Pausada';
        badge.classList.toggle('is-active', isEnabled);
        badge.classList.toggle('is-paused', !isEnabled);
    }

    async function loadEventConfig() {
        try {
            const resp = await api.data.getConfig({ bypassCache: true });
            const cfg = resp?.data || resp || {};
            const fechaInput = document.getElementById('configFechaEntrega');
            const lugarInput = document.getElementById('configLugarRetiro');
            const msgInput = document.getElementById('configMensajeCierre');
            if (fechaInput) fechaInput.value = cfg.fecha_entrega || '';
            if (lugarInput) lugarInput.value = cfg.lugar_retiro || '';
            if (msgInput) msgInput.value = cfg.mensaje_cierre || '';

            const ventasEnabled = cfg.ventas_habilitadas !== false;
            const edicionEnabled = cfg.edicion_ventas_habilitada !== false;
            const donacionesEnabled = cfg.donaciones_habilitadas !== false;

            const tVentas = document.getElementById('toggleVentasHabilitadas');
            const tEdicion = document.getElementById('toggleEdicionVentas');
            const tDonaciones = document.getElementById('toggleDonacionesHabilitadas');
            if (tVentas) tVentas.checked = ventasEnabled;
            if (tEdicion) tEdicion.checked = edicionEnabled;
            if (tDonaciones) tDonaciones.checked = donacionesEnabled;

            syncToggleBadge('badgeVentasHabilitadas', ventasEnabled);
            syncToggleBadge('badgeEdicionVentas', edicionEnabled);
            syncToggleBadge('badgeDonacionesHabilitadas', donacionesEnabled);
            updateConfigPreviews();
        } catch (err) {
            showError(err.message || 'Error cargando configuración');
        }
    }

    // ---- Dashboard (parallel fetch + contextual skeleton) ----

    async function loadDashboard() {
        const recentContainer = document.getElementById('recentSalesContainer');
        renderTableBlockSkeleton(recentContainer, 5, 6);

        try {
            const [statsResp, dataResp] = await Promise.all([
                api.sales.getStatistics({ limit: 10, page: 1 }),
                api.data.getInitialData()
            ]);

            const statsData = statsResp?.data || statsResp || {};
            const resumen = statsData.resumen || {};
            const dataInfo = dataResp?.data || dataResp || {};

            const totalVentasEl = document.getElementById('totalVentas');
            const totalMontoEl = document.getElementById('totalMonto');
            const totalVendEl = document.getElementById('totalVendedores');
            if (totalVentasEl) totalVentasEl.textContent = String(resumen.ventas_totales || 0);
            if (totalMontoEl) totalMontoEl.textContent = `$${(resumen.total_cobrado || 0).toFixed(2)}`;
            if (totalVendEl) totalVendEl.textContent = String((dataInfo.vendedores || []).length);

            renderRecentSales((statsData.ventas || []).slice(0, 10));
        } catch (err) {
            showError(`Error cargando el dashboard: ${err.message}`);
            if (recentContainer) {
                clearChildren(recentContainer);
                recentContainer.appendChild(el('p', { className: 'no-data', text: 'Error cargando ventas recientes' }));
            }
        }
    }

    function renderRecentSales(sales) {
        const containerEl = document.getElementById('recentSalesContainer');
        if (!containerEl) return;
        clearChildren(containerEl);

        if (!sales || sales.length === 0) {
            containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay ventas registradas' }));
            return;
        }

        const tbody = el('tbody', {}, sales.map((v) => {
            const total = Number(v.total) || 0;
            return el('tr', { className: v.estado === 'cancelada' ? 'cancelada' : '' }, [
                el('td', { dataset: { label: 'ID' }, text: `#${v.id}` }),
                el('td', { dataset: { label: 'Vendedor' }, text: v.vendedor || '' }),
                el('td', { dataset: { label: 'Cliente' }, text: v.cliente || '' }),
                el('td', { dataset: { label: 'Total' }, text: `$${total.toFixed(2)}` }),
                el('td', { dataset: { label: 'Estado' } }, [el('strong', { text: formatEstado(v.estado) })]),
                el('td', { dataset: { label: 'Fecha' }, text: v.created_at ? new Date(v.created_at).toLocaleDateString() : '-' })
            ]);
        }));

        containerEl.appendChild(
            el('table', {}, [
                el('thead', {}, [
                    el('tr', {}, ['ID', 'Vendedor', 'Cliente', 'Total', 'Estado', 'Fecha'].map((h) => el('th', { text: h })))
                ]),
                tbody
            ])
        );
    }

    // ---- Products & Combos ----

    function addComponenteRow(formType, productoId = '', cantidad = 1) {
        const list = document.getElementById(formType === 'new' ? 'newProductComponentesList' : 'editProductComponentesList');
        if (!list) return;

        const select = el('select', {
            className: `combo-comp-select ${formType}-comp-select`,
            'aria-label': 'Producto componente del combo',
            required: true
        }, [
            el('option', { value: '', text: 'Seleccione producto...' }),
            ...state.productosCache
                .filter((p) => !p.es_combo)
                .map((p) => el('option', {
                    value: p.id,
                    selected: p.id === parseInt(productoId, 10),
                    text: p.tipo_pizza
                }))
        ]);

        const qty = el('input', {
            type: 'number',
            className: `combo-comp-qty ${formType}-comp-qty`,
            'aria-label': 'Cantidad del componente',
            value: cantidad,
            min: 1,
            required: true
        });

        const qtyGroup = el('div', { className: 'combo-qty-group' }, [
            el('span', { className: 'combo-qty-prefix', text: 'Cant.' }),
            qty
        ]);

        const removeBtn = el('button', {
            type: 'button',
            className: 'btn-remove-component',
            title: 'Quitar producto',
            'aria-label': 'Quitar producto'
        }, [icon('close')]);

        const row = el('div', { className: 'componente-row' }, [select, qtyGroup, removeBtn]);

        list.appendChild(row);
    }

    function readComboComponents(formType) {
        const selects = document.querySelectorAll(`.${formType}-comp-select`);
        const qtys = document.querySelectorAll(`.${formType}-comp-qty`);
        const list = [];
        for (let i = 0; i < selects.length; i++) {
            const prodId = parseInt(selects[i].value, 10);
            const qty = parseInt(qtys[i]?.value, 10);
            if (prodId > 0 && qty > 0) {
                list.push({ producto_id: prodId, cantidad: qty });
            }
        }
        return list;
    }

    async function loadProductos(bypassCache = false) {
        const containerEl = document.getElementById('productosTableContainer');
        renderTableBlockSkeleton(containerEl, 4, 4);

        try {
            const resp = await api.products.list({ bypassCache });
            const productos = Array.isArray(resp) ? resp : (resp?.data || []);
            state.productosCache = productos;
            clearChildren(containerEl);

            if (productos.length === 0) {
                containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay productos registrados' }));
                return;
            }

            const tbody = el('tbody', {}, productos.map((p) => el('tr', {}, [
                el('td', { dataset: { label: 'Producto' } }, [el('strong', { text: p.tipo_pizza })]),
                el('td', { dataset: { label: 'Descripción' }, text: p.descripcion || '-' }),
                el('td', { dataset: { label: 'Precio' }, text: `$${(p.precio || 0).toFixed(2)}` }),
                el('td', { dataset: { label: 'Acciones' } }, [
                    el('div', { className: 'table-actions' }, [
                        el('button', { type: 'button', className: 'btn-small btn-edit', dataset: { action: 'edit-product', id: p.id }, text: 'Editar' }),
                        el('button', { type: 'button', className: 'btn-small btn-delete', dataset: { action: 'delete-product', id: p.id }, text: 'Eliminar' })
                    ])
                ])
            ])));

            containerEl.appendChild(el('table', {}, [
                el('thead', {}, [el('tr', {}, ['Producto', 'Descripción', 'Precio', 'Acciones'].map((h) => el('th', { text: h })))]),
                tbody
            ]));
        } catch (err) {
            clearChildren(containerEl);
            containerEl.appendChild(el('p', { className: 'no-data', text: 'Error cargando productos' }));
        }
    }

    function openEditProductModal(productId) {
        const prod = state.productosCache.find((p) => p.id === parseInt(productId, 10));
        if (!prod) return;

        document.getElementById('editProductId').value = String(prod.id);
        document.getElementById('editProductName').value = prod.tipo_pizza;
        document.getElementById('editProductDesc').value = prod.descripcion || '';
        document.getElementById('editProductPrice').value = String(prod.precio);

        const esComboEl = document.getElementById('editProductEsCombo');
        if (esComboEl) {
            esComboEl.checked = Boolean(prod.es_combo);
            document.getElementById('editProductComponentesContainer')?.classList.toggle('hidden', !prod.es_combo);
        }

        const list = document.getElementById('editProductComponentesList');
        if (list) {
            clearChildren(list);
            if (prod.es_combo && Array.isArray(prod.componentes)) {
                prod.componentes.forEach((c) => addComponenteRow('edit', c.producto_id, c.cantidad));
            }
        }

        document.getElementById('modalEditarProducto')?.classList.remove('hidden');
    }

    function closeEditProductModal() {
        document.getElementById('modalEditarProducto')?.classList.add('hidden');
        document.getElementById('editProductForm')?.reset();
    }

    // ---- Vendors ----

    async function loadVendedores(bypassCache = false) {
        const containerEl = document.getElementById('vendedoresTableContainer');
        renderTableBlockSkeleton(containerEl, 4, 2);

        try {
            const resp = await api.vendors.list({ bypassCache });
            const vendedores = Array.isArray(resp) ? resp : (resp?.data || []);
            clearChildren(containerEl);

            if (vendedores.length === 0) {
                containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay vendedores registrados' }));
                return;
            }

            const tbody = el('tbody', {}, vendedores.map((v) => el('tr', {}, [
                el('td', { dataset: { label: 'Nombre' } }, [el('strong', { text: v.nombre || 'Sin nombre' })]),
                el('td', { dataset: { label: 'Acciones' } }, [
                    el('div', { className: 'table-actions' }, [
                        el('button', { type: 'button', className: 'btn-small btn-edit', dataset: { action: 'edit-vendor', id: v.id, name: v.nombre || '' }, text: 'Editar' }),
                        el('button', { type: 'button', className: 'btn-small btn-delete', dataset: { action: 'delete-vendor', id: v.id }, text: 'Eliminar' })
                    ])
                ])
            ])));

            containerEl.appendChild(el('table', {}, [
                el('thead', {}, [el('tr', {}, ['Nombre', 'Acciones'].map((h) => el('th', { text: h })))]),
                tbody
            ]));
        } catch {
            clearChildren(containerEl);
            containerEl.appendChild(el('p', { className: 'no-data', text: 'Error cargando vendedores' }));
        }
    }

    function openEditVendorModal(id, nombre) {
        document.getElementById('editVendedorId').value = String(id);
        document.getElementById('editVendedorName').value = nombre;
        document.getElementById('modalEditarVendedor')?.classList.remove('hidden');
    }

    function closeEditVendorModal() {
        document.getElementById('modalEditarVendedor')?.classList.add('hidden');
        document.getElementById('editVendedorForm')?.reset();
    }

    // ---- Donations ----

    async function loadDonaciones(bypassCache = false) {
        const containerEl = document.getElementById('donacionesTableContainer');
        renderTableBlockSkeleton(containerEl, 4, 7);

        try {
            const resp = await api.donations.list({ limit: 100, page: 1, bypassCache });
            const donaciones = Array.isArray(resp) ? resp : (resp?.data || []);
            clearChildren(containerEl);

            if (donaciones.length === 0) {
                containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay donaciones registradas' }));
                return;
            }

            const tbody = el('tbody', {}, donaciones.map((d) => {
                const monto = Number(d.monto) || 0;
                const pago = d.payment_method === 'efectivo' ? 'Efectivo' : 'Transferencia';
                const fecha = d.created_at ? new Date(d.created_at).toLocaleDateString() : '-';
                return el('tr', {}, [
                    el('td', { dataset: { label: 'ID' }, text: `#${d.id}` }),
                    el('td', { dataset: { label: 'Donante' } }, [el('strong', { text: d.nombre || 'Anónimo' })]),
                    el('td', { dataset: { label: 'Teléfono' }, text: d.telefono ? String(d.telefono) : '-' }),
                    el('td', { dataset: { label: 'Monto' }, className: 'donation-amount-cell', text: `$${monto.toFixed(2)}` }),
                    el('td', { dataset: { label: 'Pago' }, text: pago }),
                    el('td', { dataset: { label: 'Fecha' }, text: fecha }),
                    el('td', { dataset: { label: 'Acciones' } }, [
                        el('div', { className: 'table-actions' }, [
                            el('button', { type: 'button', className: 'btn-small btn-delete', dataset: { action: 'delete-donation', id: d.id }, text: 'Eliminar' })
                        ])
                    ])
                ]);
            }));

            containerEl.appendChild(el('table', { className: 'admin-table donations-table' }, [
                el('thead', {}, [el('tr', {}, ['ID', 'Donante', 'Teléfono', 'Monto', 'Pago', 'Fecha', 'Acciones'].map((h) => el('th', { text: h })))]),
                tbody
            ]));
        } catch (err) {
            clearChildren(containerEl);
            containerEl.appendChild(el('p', { className: 'no-data', text: 'Error cargando donaciones' }));
            showError(err.message || 'Error al cargar donaciones');
        }
    }

    async function deleteDonation(id) {
        if (!window.confirm('¿Estás seguro de que deseas eliminar esta donación?')) return;
        try {
            await api.donations.delete(id);
            showSuccess('Donación eliminada exitosamente');
            await loadDonaciones(true);
            loadDashboard();
        } catch (err) {
            showError(err.message || 'Error al eliminar donación');
        }
    }

    // ---- Users (canonical REST /api/v1/usuarios — superadmin only) ----

    function formatDateTime(iso) {
        if (!iso) return 'Nunca';
        const d = new Date(iso);
        if (Number.isNaN(d.getTime())) return '-';
        return d.toLocaleString('es-AR', {
            day: '2-digit',
            month: '2-digit',
            year: 'numeric',
            hour: '2-digit',
            minute: '2-digit'
        });
    }

    async function loadUsuarios() {
        const containerEl = document.getElementById('usuariosTableContainer');
        renderTableBlockSkeleton(containerEl, 3, 5);

        try {
            const resp = await api.users.list();
            const usuarios = Array.isArray(resp) ? resp : (resp?.data || []);
            state.usuariosCache = usuarios;
            clearChildren(containerEl);

            if (usuarios.length === 0) {
                containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay usuarios registrados' }));
                return;
            }

            const tbody = el('tbody', {}, usuarios.map((u) => {
                const isSelf = state.currentUser && u.id === state.currentUser.id;
                const isActive = u.activo !== false;
                const isSuper = u.rol === 'superadmin';
                const actions = [
                    el('button', { type: 'button', className: 'btn-small btn-edit', dataset: { action: 'edit-user', id: u.id }, text: 'Editar' })
                ];
                if (!isSelf) {
                    actions.push(
                        el('button', {
                            type: 'button',
                            className: `btn-small btn-toggle-status ${isActive ? 'is-active' : 'is-inactive'}`,
                            dataset: { action: 'toggle-user-status', id: u.id, active: String(!isActive) },
                            text: isActive ? 'Desactivar' : 'Activar'
                        }),
                        el('button', { type: 'button', className: 'btn-small btn-delete', dataset: { action: 'delete-user', id: u.id }, text: 'Eliminar' })
                    );
                }

                return el('tr', { className: isActive ? '' : 'user-row-inactive' }, [
                    el('td', { dataset: { label: 'Usuario' } }, [
                        el('span', {}, [
                            el('strong', { text: u.username }),
                            isSelf ? el('span', { className: 'self-tag', text: ' (Vos)' }) : ''
                        ])
                    ]),
                    el('td', { dataset: { label: 'Rol' } }, [
                        el('span', {
                            className: `role-badge ${isSuper ? 'role-superadmin' : 'role-admin'}`,
                            text: isSuper ? 'Superadmin' : 'Admin'
                        })
                    ]),
                    el('td', { dataset: { label: 'Estado' } }, [
                        el('span', {
                            className: `status-badge ${isActive ? 'status-active' : 'status-inactive'}`,
                            text: isActive ? 'Activo' : 'Inactivo'
                        })
                    ]),
                    el('td', { dataset: { label: 'Último ingreso' }, text: formatDateTime(u.last_login_at) }),
                    el('td', { dataset: { label: 'Acciones' } }, [el('div', { className: 'table-actions' }, actions)])
                ]);
            }));

            containerEl.appendChild(el('table', { className: 'admin-table users-table' }, [
                el('thead', {}, [el('tr', {}, ['Usuario', 'Rol', 'Estado', 'Último ingreso', 'Acciones'].map((h) => el('th', { text: h })))]),
                tbody
            ]));
        } catch (err) {
            clearChildren(containerEl);
            containerEl.appendChild(el('p', { className: 'no-data', text: 'Error cargando usuarios' }));
            showError(err.message || 'Error al cargar usuarios');
        }
    }

    function openEditUserModal(id) {
        const user = state.usuariosCache.find((u) => u.id === parseInt(id, 10));
        if (!user) return;
        const idInput = document.getElementById('editUsuarioId');
        idInput.value = String(user.id);
        idInput.dataset.rol = user.rol || 'admin';
        document.getElementById('editUsuarioUsername').value = user.username;
        const rolSelect = document.getElementById('editUsuarioRol');
        if (rolSelect) rolSelect.value = user.rol === 'superadmin' ? 'superadmin' : 'admin';
        document.getElementById('editUsuarioPassword').value = '';
        document.getElementById('editUsuarioModal')?.classList.remove('hidden');
    }

    function closeEditUserModal() {
        document.getElementById('editUsuarioModal')?.classList.add('hidden');
        document.getElementById('editUsuarioForm')?.reset();
    }

    async function toggleUserStatus(id, nextActive) {
        const verb = nextActive ? 'activar' : 'desactivar';
        if (!window.confirm(`¿Estás seguro de que deseas ${verb} este usuario?`)) return;
        try {
            await api.users.setStatus(id, nextActive);
            showSuccess(nextActive ? 'Usuario activado exitosamente' : 'Usuario desactivado exitosamente');
            await loadUsuarios();
        } catch (err) {
            showError(err.message || `Error al ${verb} usuario`);
        }
    }

    async function deleteUser(id) {
        if (!window.confirm('¿Estás seguro de que deseas eliminar este usuario? Sus registros de auditoría se conservarán.')) return;
        try {
            await api.users.delete(id);
            showSuccess('Usuario eliminado exitosamente');
            await loadUsuarios();
        } catch (err) {
            showError(err.message || 'Error al eliminar usuario');
        }
    }

    // ---- Audit Logs (superadmin only) ----

    const AUDIT_ACTION_LABELS = {
        LOGIN_SUCCESS: 'Login',
        LOGIN_FAILED: 'Login fallido',
        LOGOUT: 'Logout',
        USER_CREATE: 'Crear usuario',
        USER_UPDATE: 'Editar usuario',
        USER_STATUS_CHANGE: 'Estado usuario',
        USER_DELETE: 'Eliminar usuario',
        PRODUCT_CREATE: 'Crear producto',
        PRODUCT_UPDATE: 'Editar producto',
        PRODUCT_DELETE: 'Eliminar producto',
        VENDOR_CREATE: 'Crear vendedor',
        VENDOR_UPDATE: 'Editar vendedor',
        VENDOR_DELETE: 'Eliminar vendedor',
        SALE_CREATE: 'Crear venta',
        SALE_UPDATE: 'Editar venta',
        DONATION_CREATE: 'Nueva donación',
        DONATION_DELETE: 'Eliminar donación',
        CONFIG_UPDATE: 'Editar config',
        CLEAR_DATABASE: 'Limpiar BD'
    };

    function getAuditActionVariant(accion) {
        if (!accion) return 'neutral';
        if (accion.includes('DELETE') || accion === 'LOGIN_FAILED' || accion === 'CLEAR_DATABASE') return 'danger';
        if (accion.includes('CREATE') || accion === 'LOGIN_SUCCESS') return 'success';
        return 'info';
    }

    const AUDIT_DETAIL_KEY_LABELS = {
        estado: 'Estado',
        payment_method: 'Pago',
        tipo_entrega: 'Entrega',
        items_count: 'Ítems',
        vendedor: 'Vendedor',
        vendedor_id: 'Vendedor ID',
        monto: 'Monto',
        con_nombre: 'Con nombre',
        reason: 'Motivo',
        toggle: 'Módulo',
        activo: 'Activo',
        rol: 'Rol',
        username: 'Usuario',
        fecha_entrega: 'Fecha entrega',
        lugar_retiro: 'Lugar retiro',
        ventas_habilitadas: 'Ventas',
        edicion_ventas_habilitada: 'Edición',
        donaciones_habilitadas: 'Donaciones',
        mensaje_cierre: 'Mensaje cierre'
    };

    function formatAuditDetailValue(val) {
        if (val === true) return 'Sí';
        if (val === false) return 'No';
        if (typeof val === 'object') return JSON.stringify(val);
        return String(val);
    }

    function renderAuditDetails(detalles) {
        if (!detalles || typeof detalles !== 'object') {
            return el('span', { className: 'audit-detail-empty', text: '-' });
        }
        const entries = Object.entries(detalles)
            .filter(([, val]) => val !== undefined && val !== null && val !== '');
        if (entries.length === 0) {
            return el('span', { className: 'audit-detail-empty', text: '-' });
        }
        return el('div', { className: 'audit-details-list' }, entries.map(([k, val]) => {
            const label = AUDIT_DETAIL_KEY_LABELS[k] || k;
            return el('span', { className: 'audit-detail-chip' }, [
                el('span', { className: 'audit-detail-key', text: `${label}:` }),
                ' ',
                formatAuditDetailValue(val)
            ]);
        }));
    }

    function getAuditResultBadge(resultado) {
        if (resultado === 'error') {
            return { className: 'status-badge status-inactive', text: 'Error' };
        }
        if (resultado === 'blocked') {
            return { className: 'status-badge audit-warning', text: 'Bloqueado' };
        }
        return { className: 'status-badge status-active', text: 'OK' };
    }

    function updateAuditPaginationUI() {
        const display = document.getElementById('currentAuditPageDisplay');
        if (display) display.textContent = `Página ${state.auditPage}`;
        const prev = document.getElementById('btnPrevAuditPage');
        const next = document.getElementById('btnNextAuditPage');
        if (prev) prev.disabled = state.auditPage <= 1;
        if (next) next.disabled = (state.auditLogs || []).length < state.auditLimit;
    }

    async function loadAuditLogs() {
        const containerEl = document.getElementById('auditLogsTableContainer');
        renderTableBlockSkeleton(containerEl, 6, 7);

        const accion = document.getElementById('auditFilterAccion')?.value || '';
        const entidad = document.getElementById('auditFilterEntidad')?.value || '';

        try {
            const resp = await api.audit.list({
                accion,
                entidad,
                limit: state.auditLimit,
                page: state.auditPage
            });
            const logs = Array.isArray(resp) ? resp : (resp?.data || []);
            state.auditLogs = logs;
            clearChildren(containerEl);

            if (logs.length === 0) {
                containerEl.appendChild(el('p', { className: 'no-data', text: 'No hay registros de auditoría para los filtros seleccionados' }));
                updateAuditPaginationUI();
                return;
            }

            const tbody = el('tbody', {}, logs.map((l) => {
                const entityLabel = l.entidad_id ? `${l.entidad} #${l.entidad_id}` : (l.entidad || '-');
                const variant = getAuditActionVariant(l.accion);
                const resultBadge = getAuditResultBadge(l.resultado);
                return el('tr', {}, [
                    el('td', { dataset: { label: 'Fecha' }, className: 'audit-col-date', text: formatDateTime(l.created_at) }),
                    el('td', { dataset: { label: 'Usuario' } }, [
                        el('div', {}, [
                            el('strong', { text: l.username || 'publico' }),
                            l.rol ? el('div', { className: 'audit-role-sub', text: l.rol }) : ''
                        ])
                    ]),
                    el('td', { dataset: { label: 'Acción' } }, [
                        el('span', {
                            className: `audit-action-badge audit-${variant}`,
                            text: AUDIT_ACTION_LABELS[l.accion] || l.accion
                        })
                    ]),
                    el('td', { dataset: { label: 'Entidad' }, className: 'audit-col-entity', text: entityLabel }),
                    el('td', { dataset: { label: 'Detalle' }, className: 'audit-details-cell' }, [renderAuditDetails(l.detalles)]),
                    el('td', { dataset: { label: 'IP' }, className: 'audit-col-ip', text: l.ip || '-' }),
                    el('td', { dataset: { label: 'Resultado' } }, [
                        el('span', {
                            className: resultBadge.className,
                            text: resultBadge.text
                        })
                    ])
                ]);
            }));

            containerEl.appendChild(el('table', { className: 'admin-table audit-table' }, [
                el('thead', {}, [el('tr', {}, ['Fecha', 'Usuario', 'Acción', 'Entidad', 'Detalle', 'IP', 'Resultado'].map((h) => el('th', { text: h })))]),
                tbody
            ]));
            updateAuditPaginationUI();
        } catch (err) {
            clearChildren(containerEl);
            containerEl.appendChild(el('p', { className: 'no-data', text: 'Error cargando auditoría' }));
            showError(err.message || 'Error al cargar registros de auditoría');
        }
    }

    // ---- Bind all event listeners once ----

    function bindEventListeners() {
        document.querySelectorAll('.menu-link').forEach((link) => {
            link.addEventListener('click', (e) => {
                e.preventDefault();
                showSection(link.dataset.section);
                document.querySelectorAll('.menu-link').forEach((l) => l.classList.remove('active'));
                link.classList.add('active');
                closeSidebar();
            });
        });

        document.getElementById('hamburgerBtn')?.addEventListener('click', toggleSidebar);
        sidebarOverlay?.addEventListener('click', closeSidebar);

        const openLogout = () => logoutModal?.classList.remove('hidden');
        const closeLogout = () => logoutModal?.classList.add('hidden');
        document.getElementById('logoutBtn')?.addEventListener('click', openLogout);
        document.getElementById('logoutBtnHeader')?.addEventListener('click', openLogout);
        document.getElementById('closeLogoutModal')?.addEventListener('click', closeLogout);
        document.getElementById('cancelLogout')?.addEventListener('click', closeLogout);
        document.getElementById('confirmLogout')?.addEventListener('click', () => auth.logout());
        logoutModal?.addEventListener('click', (e) => { if (e.target === logoutModal) closeLogout(); });

        // Delete product modal
        const closeDelProd = () => { deleteProductModal?.classList.add('hidden'); state.productIdToDelete = null; };
        document.getElementById('closeDeleteProductModal')?.addEventListener('click', closeDelProd);
        document.getElementById('cancelDeleteProduct')?.addEventListener('click', closeDelProd);
        deleteProductModal?.addEventListener('click', (e) => { if (e.target === deleteProductModal) closeDelProd(); });
        document.getElementById('confirmDeleteProduct')?.addEventListener('click', async () => {
            if (!state.productIdToDelete) return;
            try {
                await api.products.delete(state.productIdToDelete);
                showSuccess('Producto eliminado exitosamente');
                closeDelProd();
                await loadProductos(true);
            } catch (err) {
                showError(err.message || 'Error eliminando producto');
            }
        });

        // Delete vendor modal
        const closeDelVend = () => { deleteVendedorModal?.classList.add('hidden'); state.vendedorIdToDelete = null; };
        document.getElementById('closeDeleteVendedorModal')?.addEventListener('click', closeDelVend);
        document.getElementById('cancelDeleteVendedor')?.addEventListener('click', closeDelVend);
        deleteVendedorModal?.addEventListener('click', (e) => { if (e.target === deleteVendedorModal) closeDelVend(); });
        document.getElementById('confirmDeleteVendedor')?.addEventListener('click', async () => {
            if (!state.vendedorIdToDelete) return;
            try {
                await api.vendors.delete(state.vendedorIdToDelete);
                showSuccess('Vendedor eliminado exitosamente');
                closeDelVend();
                await loadVendedores(true);
            } catch (err) {
                showError(err.message || 'Error eliminando vendedor');
            }
        });

        // Edit modals close
        document.getElementById('closeModalProducto')?.addEventListener('click', closeEditProductModal);
        document.getElementById('cancelModalProducto')?.addEventListener('click', closeEditProductModal);
        document.getElementById('closeModalVendedor')?.addEventListener('click', closeEditVendorModal);
        document.getElementById('cancelModalVendedor')?.addEventListener('click', closeEditVendorModal);
        document.getElementById('closeEditUsuarioModal')?.addEventListener('click', closeEditUserModal);
        document.getElementById('cancelEditUsuario')?.addEventListener('click', closeEditUserModal);

        // Delegated action buttons & combo component row removal
        document.addEventListener('click', (e) => {
            const removeComp = e.target.closest('.btn-remove-component');
            if (removeComp) {
                removeComp.closest('.componente-row')?.remove();
                return;
            }
            const btn = e.target.closest('[data-action]');
            if (!btn) return;
            const action = btn.dataset.action;
            const id = btn.dataset.id;
            if (action === 'edit-product') openEditProductModal(id);
            else if (action === 'delete-product') { state.productIdToDelete = id; deleteProductModal?.classList.remove('hidden'); }
            else if (action === 'edit-vendor') openEditVendorModal(id, btn.dataset.name || '');
            else if (action === 'delete-vendor') { state.vendedorIdToDelete = id; deleteVendedorModal?.classList.remove('hidden'); }
            else if (action === 'edit-user') openEditUserModal(id);
            else if (action === 'toggle-user-status') toggleUserStatus(id, btn.dataset.active === 'true');
            else if (action === 'delete-user') deleteUser(id);
            else if (action === 'delete-donation') deleteDonation(id);
        });

        // Combo toggles
        document.getElementById('newProductEsCombo')?.addEventListener('change', (e) => {
            const box = document.getElementById('newProductComponentesContainer');
            box?.classList.toggle('hidden', !e.target.checked);
            if (e.target.checked && document.getElementById('newProductComponentesList')?.children.length === 0) {
                addComponenteRow('new');
            }
        });
        document.getElementById('btnAddComponenteNew')?.addEventListener('click', () => addComponenteRow('new'));

        document.getElementById('editProductEsCombo')?.addEventListener('change', (e) => {
            const box = document.getElementById('editProductComponentesContainer');
            box?.classList.toggle('hidden', !e.target.checked);
            if (e.target.checked && document.getElementById('editProductComponentesList')?.children.length === 0) {
                addComponenteRow('edit');
            }
        });
        document.getElementById('btnAddComponenteEdit')?.addEventListener('click', () => addComponenteRow('edit'));

        // Forms
        document.getElementById('productForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const esCombo = Boolean(document.getElementById('newProductEsCombo')?.checked);
            const payload = {
                tipo_pizza: (document.getElementById('newProductName')?.value || '').trim(),
                descripcion: (document.getElementById('newProductDesc')?.value || '').trim(),
                precio: parseFloat(document.getElementById('newProductPrice')?.value),
                es_combo: esCombo,
                componentes: esCombo ? readComboComponents('new') : []
            };
            const errMsg = validateProductInput(payload);
            if (errMsg) { showError(errMsg); return; }
            try {
                await api.products.create(payload);
                showSuccess('Producto creado exitosamente');
                e.target.reset();
                document.getElementById('newProductComponentesContainer')?.classList.add('hidden');
                clearChildren(document.getElementById('newProductComponentesList'));
                await loadProductos(true);
            } catch (err) {
                showError(err.message || 'Error creando producto');
            }
        });

        document.getElementById('editProductForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const id = document.getElementById('editProductId')?.value;
            const esCombo = Boolean(document.getElementById('editProductEsCombo')?.checked);
            const payload = {
                tipo_pizza: (document.getElementById('editProductName')?.value || '').trim(),
                descripcion: (document.getElementById('editProductDesc')?.value || '').trim(),
                precio: parseFloat(document.getElementById('editProductPrice')?.value),
                activo: true,
                es_combo: esCombo,
                componentes: esCombo ? readComboComponents('edit') : []
            };
            const errMsg = validateProductInput(payload);
            if (errMsg) { showError(errMsg); return; }
            try {
                await api.products.update(id, payload);
                showSuccess('Producto actualizado exitosamente');
                closeEditProductModal();
                await loadProductos(true);
            } catch (err) {
                showError(err.message || 'Error actualizando producto');
            }
        });

        document.getElementById('vendedorForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const nombre = (document.getElementById('newVendedorName')?.value || '').trim();
            const errMsg = validateVendorInput(nombre);
            if (errMsg) { showError(errMsg); return; }
            try {
                await api.vendors.create({ nombre });
                showSuccess('Vendedor creado exitosamente');
                e.target.reset();
                await loadVendedores(true);
            } catch (err) {
                showError(err.message || 'Error creando vendedor');
            }
        });

        document.getElementById('editVendedorForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const id = document.getElementById('editVendedorId')?.value;
            const nombre = (document.getElementById('editVendedorName')?.value || '').trim();
            const errMsg = validateVendorInput(nombre);
            if (errMsg) { showError(errMsg); return; }
            try {
                await api.vendors.update(id, { nombre });
                showSuccess('Vendedor actualizado exitosamente');
                closeEditVendorModal();
                await loadVendedores(true);
            } catch (err) {
                showError(err.message || 'Error actualizando vendedor');
            }
        });

        document.getElementById('usuarioForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const username = (document.getElementById('newUsuarioUsername')?.value || '').trim();
            const password = document.getElementById('newUsuarioPassword')?.value || '';
            const rol = document.getElementById('newUsuarioRol')?.value || 'admin';
            const errorDiv = document.getElementById('usuarioFormError');
            if (errorDiv) { errorDiv.classList.remove('show'); errorDiv.textContent = ''; }

            const errMsg = validateUserInput({ username, password, requirePassword: true });
            if (errMsg) {
                if (errorDiv) { errorDiv.textContent = errMsg; errorDiv.classList.add('show'); }
                showError(errMsg);
                return;
            }
            try {
                await api.users.create({ username, password, rol });
                e.target.reset();
                showSuccess('Administrador creado exitosamente');
                await loadUsuarios();
            } catch (err) {
                const msg = err.message || 'Error al crear administrador';
                if (errorDiv) { errorDiv.textContent = msg; errorDiv.classList.add('show'); }
                showError(msg);
            }
        });

        document.getElementById('editUsuarioForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const idInput = document.getElementById('editUsuarioId');
            const id = idInput?.value;
            const username = (document.getElementById('editUsuarioUsername')?.value || '').trim();
            const password = document.getElementById('editUsuarioPassword')?.value || '';
            const rol = document.getElementById('editUsuarioRol')?.value || idInput?.dataset.rol || 'admin';
            const errorDiv = document.getElementById('editUsuarioError');
            if (errorDiv) { errorDiv.classList.remove('show'); errorDiv.textContent = ''; }

            const errMsg = validateUserInput({ username, password, requirePassword: false });
            if (errMsg) {
                if (errorDiv) { errorDiv.textContent = errMsg; errorDiv.classList.add('show'); }
                showError(errMsg);
                return;
            }
            const payload = { username, rol, ...(password ? { password } : {}) };
            try {
                await api.users.update(id, payload);
                closeEditUserModal();
                showSuccess('Administrador actualizado exitosamente');
                await loadUsuarios();
            } catch (err) {
                const msg = err.message || 'Error al actualizar administrador';
                if (errorDiv) { errorDiv.textContent = msg; errorDiv.classList.add('show'); }
                showError(msg);
            }
        });

        // Audit log filters & pagination
        document.getElementById('auditFilterAccion')?.addEventListener('change', () => {
            state.auditPage = 1;
            loadAuditLogs();
        });
        document.getElementById('auditFilterEntidad')?.addEventListener('change', () => {
            state.auditPage = 1;
            loadAuditLogs();
        });
        document.getElementById('btnRefreshAudit')?.addEventListener('click', () => loadAuditLogs());
        document.getElementById('btnPrevAuditPage')?.addEventListener('click', () => {
            if (state.auditPage > 1) {
                state.auditPage--;
                loadAuditLogs();
            }
        });
        document.getElementById('btnNextAuditPage')?.addEventListener('click', () => {
            if ((state.auditLogs || []).length === state.auditLimit) {
                state.auditPage++;
                loadAuditLogs();
            }
        });

        const toggleBindings = [
            { inputId: 'toggleVentasHabilitadas', badgeId: 'badgeVentasHabilitadas', field: 'ventas_habilitadas', label: 'Carga de nuevas ventas' },
            { inputId: 'toggleEdicionVentas', badgeId: 'badgeEdicionVentas', field: 'edicion_ventas_habilitada', label: 'Edición de ventas y entregas' },
            { inputId: 'toggleDonacionesHabilitadas', badgeId: 'badgeDonacionesHabilitadas', field: 'donaciones_habilitadas', label: 'Carga de donaciones' }
        ];
        toggleBindings.forEach(({ inputId, badgeId, field, label }) => {
            const input = document.getElementById(inputId);
            input?.addEventListener('change', async () => {
                const nextValue = input.checked;
                input.disabled = true;
                syncToggleBadge(badgeId, nextValue);
                try {
                    await api.data.updateConfig({ [field]: nextValue });
                    showSuccess(`${label}: ${nextValue ? 'activada' : 'pausada'}`);
                } catch (err) {
                    input.checked = !nextValue;
                    syncToggleBadge(badgeId, !nextValue);
                    showError(err.message || 'Error actualizando el control de carga');
                } finally {
                    input.disabled = false;
                }
            });
        });

        document.getElementById('closureMessageForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const mensaje_cierre = (document.getElementById('configMensajeCierre')?.value || '').trim();
            try {
                await api.data.updateConfig({ mensaje_cierre });
                showSuccess('Mensaje de cierre guardado exitosamente');
            } catch (err) {
                showError(err.message || 'Error guardando el mensaje de cierre');
            }
        });

        document.getElementById('configFechaEntrega')?.addEventListener('input', updateConfigPreviews);
        document.getElementById('configLugarRetiro')?.addEventListener('input', updateConfigPreviews);

        document.getElementById('eventConfigForm')?.addEventListener('submit', async (e) => {
            e.preventDefault();
            const fecha_entrega = (document.getElementById('configFechaEntrega')?.value || '').trim();
            const lugar_retiro = (document.getElementById('configLugarRetiro')?.value || '').trim();
            if (!fecha_entrega || !lugar_retiro) {
                showError('Completá la fecha de entrega y el lugar de retiro.');
                return;
            }
            try {
                await api.data.updateConfig({ fecha_entrega, lugar_retiro });
                showSuccess('Configuración de entrega guardada exitosamente');
                updateConfigPreviews();
            } catch (err) {
                showError(err.message || 'Error guardando configuración');
            }
        });

        document.getElementById('clearDatabaseBtn')?.addEventListener('click', async () => {
            if (!window.confirm('⚠️ ADVERTENCIA: Esto eliminará TODOS los datos operativos (ventas, detalles, clientes, vendedores y productos) manteniendo los usuarios.\n\n¿Estás seguro?')) return;
            if (!window.confirm('Esta es la última advertencia. Esta acción NO SE PUEDE DESHACER.\n\n¿Realmente quieres continuar?')) return;
            try {
                await api.data.clearDatabase();
                showSuccess('Base de datos limpiada exitosamente. Recargando...');
                setTimeout(() => window.location.reload(), 1500);
            } catch (err) {
                showError(err.message || 'Error al limpiar la base de datos');
            }
        });
    }

    async function bootstrap() {
        const user = await auth.requireAdmin();
        if (!user) return;
        state.currentUser = user;

        // Hide superadmin-only UI sections when signed in as standard admin.
        if (!isSuperAdmin()) {
            document.querySelectorAll('[data-superadmin-only="true"]').forEach((node) => {
                node.classList.add('hidden-by-role');
            });
        }

        // Reveal admin UI only after backend verified HttpOnly session + admin/superadmin role.
        adminRoot?.classList.remove('auth-pending');

        const currentUserEl = document.getElementById('currentUser');
        const footerBadge = document.getElementById('userStatusFooter');
        const roleLabel = user.rol === 'superadmin' ? 'Superadmin' : 'Admin';
        if (currentUserEl) currentUserEl.textContent = `${user.username} (${roleLabel})`;
        if (footerBadge) {
            footerBadge.textContent = user.username;
            footerBadge.classList.add('registered');
        }

        bindEventListeners();
        preventActiveNavReload();
        await loadDashboard();
    }

    bootstrap();
    return { state, loadDashboard };
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initAdminPage());
}
