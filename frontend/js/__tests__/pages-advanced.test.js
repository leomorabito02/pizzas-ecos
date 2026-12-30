import { jest } from '@jest/globals';
import { initAdminPage } from '../pages/admin-page.js';
import { initFormPage } from '../pages/form-page.js';
import { initMySalesPage } from '../pages/my-sales-page.js';
import { initStatsPage } from '../pages/stats-page.js';
import { createSaleEditModal } from '../ui/sale-edit-modal.js';

globalThis.structuredClone ??= (v) => JSON.parse(JSON.stringify(v));

function flushPromises() {
    return new Promise((resolve) => setTimeout(resolve, 0));
}

describe('sale-edit-modal', () => {
    beforeEach(() => {
        document.body.innerHTML = `
            <div id="modalEditarVenta" class="hidden">
                <h2 id="modalEditarTitle"></h2>
                <p id="modalEditarSubtitle"></p>
                <strong id="modalEditarTotal"></strong>
                <input id="editarCliente" />
                <input id="editarTelefono" />
                <input id="editarEstado" />
                <input id="editarPago" />
                <input id="editarEntrega" />
                <div data-chip-group="editarEstado"><button class="edit-chip" data-value="pagada"></button></div>
                <div data-chip-group="editarPago"><button class="edit-chip" data-value="efectivo"></button></div>
                <div data-chip-group="editarEntrega"><button class="edit-chip" data-value="retiro"></button></div>
                <div id="clientesDropdownEditar" class="hidden"><div id="clientesListEditar"></div></div>
                <div id="productosEditables"></div>
                <select id="nuevoProductoSelect"></select>
                <input id="nuevoProductoCantidad" value="1" />
                <button class="btn-guardar-cambios" type="button">Guardar</button>
            </div>
        `;
    });

    test('opens, renders items, saves update, and closes', async () => {
        const salesApi = { update: jest.fn().mockResolvedValue({ ok: true }) };
        const onSaved = jest.fn().mockResolvedValue(undefined);
        const modal = createSaleEditModal({ salesApi, onSaved });

        modal.open({
            venta: {
                id: 7,
                version: 2,
                cliente: 'Lucía',
                telefono_cliente: 1122334455,
                estado: 'pagada',
                payment_method: 'efectivo',
                tipo_entrega: 'retiro',
                items: [{ detalle_id: 1, product_id: 10, cantidad: 2, precio: 3000, total: 6000 }]
            },
            productos: [{ id: 10, tipo_pizza: 'Muzza', precio: 3000 }],
            clientes: [{ nombre: 'Lucía', telefono: 1122334455 }],
            vendedorId: 3
        });

        expect(document.getElementById('modalEditarTitle').textContent).toBe('Editar venta #7');
        expect(document.getElementById('modalEditarTotal').textContent).toContain('6.000');

        document.querySelector('.btn-guardar-cambios').click();
        await flushPromises();
        expect(salesApi.update).toHaveBeenCalledWith(7, expect.objectContaining({
            cliente: 'Lucía',
            estado: 'pagada',
            vendedor_id: 3,
            version: 2
        }));
        expect(onSaved).toHaveBeenCalled();
        expect(document.getElementById('modalEditarVenta').classList.contains('hidden')).toBe(true);
    });
});

describe('Advanced page initialization & rendering', () => {
    beforeEach(() => {
        document.body.innerHTML = '';
        jest.clearAllMocks();
    });

    test('form-page loads initial data, renders products, and restores vendor', async () => {
        document.body.innerHTML = `
            <form id="ventaForm">
                <input id="vendedor" />
                <div id="activeVendorBarMount"></div>
                <input id="cliente" />
                <input id="telefono_cliente" />
                <div id="clientes-dropdown" class="hidden"><div id="clientes-list"></div></div>
                <div id="posProductsGrid"></div>
                <div id="pedidoItems"></div>
                <strong id="totalVenta"></strong>
                <input id="payment_method" value="efectivo" />
                <input id="estado" value="pagada" />
                <input type="radio" name="tipo_entrega" value="retiro" checked />
                <button class="btn-submit" type="submit">Guardar</button>
            </form>
            <span id="userStatusFooter"></span>
        `;
        const api = {
            data: {
                getInitialData: jest.fn().mockResolvedValue({
                    data: {
                        vendedores: [{ id: 1, nombre: 'Leo' }],
                        productos: [{ id: 10, tipo_pizza: 'Muzza', precio: 5000, descripcion: 'Clásica' }],
                        clientesPorVendedor: { Leo: [{ nombre: 'Ana', telefono: 1122334455 }] },
                        config: { ventas_habilitadas: true }
                    }
                })
            },
            sales: { create: jest.fn(), getByVendor: jest.fn().mockResolvedValue({}) }
        };
        const storage = {
            getDraft: jest.fn().mockReturnValue([]),
            saveDraft: jest.fn(),
            clearDraft: jest.fn()
        };
        const auth = {
            syncFooterStatus: jest.fn().mockResolvedValue(null),
            fetchCurrentUser: jest.fn().mockResolvedValue(null)
        };
        const vendorSession = {
            resolveAgainstCatalog: jest.fn().mockReturnValue({ id: 1, nombre: 'Leo' }),
            setSelectedVendor: jest.fn((v) => v)
        };

        const page = initFormPage({ api, storage, auth, vendorSession });
        await flushPromises();

        expect(page.state.activeVendor.nombre).toBe('Leo');
        expect(document.getElementById('posProductsGrid').querySelectorAll('.pos-product-card')).toHaveLength(1);
    });

    test('my-sales-page bootstraps and renders summary, debtors, and sales table', async () => {
        document.body.innerHTML = `
            <div id="activeVendorBarMount"></div>
            <div id="myProductosList"></div>
            <div id="myDeudoresList"></div>
            <table><tbody id="myVentasTableBody"></tbody></table>
            <input id="myFiltroCliente" />
            <button id="btnClearMyFiltroCliente" class="hidden"></button>
            <select id="myFiltroEstado"><option value="">Todas</option></select>
            <select id="myFiltroEntrega"><option value="">Todas</option></select>
            <select id="myFiltroLimit"><option value="10">10</option></select>
            <span id="myTotalVentas"></span>
            <span id="myCurrentPageDisplay"></span>
            <span id="userStatusFooter"></span>
        `;
        const api = {
            vendors: { list: jest.fn().mockResolvedValue({ data: [{ id: 1, nombre: 'Leo' }] }) },
            products: { list: jest.fn().mockResolvedValue({ data: [{ id: 10, tipo_pizza: 'Muzza', precio: 5000 }] }) },
            data: { getConfig: jest.fn().mockResolvedValue({ data: { edicion_ventas_habilitada: true } }) },
            sales: {
                getByVendor: jest.fn().mockResolvedValue({
                    data: {
                        resumen: {
                            ventas_totales: 1,
                            ventas_pagadas: 0,
                            ventas_sin_pagar: 1,
                            ventas_entregadas: 0,
                            pagado: 0,
                            deuda: 5000,
                            total: 5000,
                            productos_vendidos: [{ nombre: 'Muzza', cantidad: 1 }],
                            productos_desglosados: [{ nombre: 'Muzza', cantidad: 1 }],
                            deudores: [{ venta_id: 5, cliente: 'Carlos', payment_method: 'efectivo', total: 5000 }]
                        },
                        ventas: [{ id: 5, cliente: 'Carlos', telefono_cliente: 112233, total: 5000, estado: 'sin_pagar', payment_method: 'efectivo', tipo_entrega: 'retiro', items: [{ product_id: 10, cantidad: 1 }] }],
                        clientes: []
                    }
                })
            }
        };
        const storage = { getPreference: jest.fn().mockReturnValue(10), setPreference: jest.fn() };
        const auth = { syncFooterStatus: jest.fn().mockResolvedValue(null), fetchCurrentUser: jest.fn().mockResolvedValue(null) };
        const vendorSession = { resolveAgainstCatalog: jest.fn().mockReturnValue({ id: 1, nombre: 'Leo' }), setSelectedVendor: jest.fn((v) => v) };

        initMySalesPage({ api, storage, auth, vendorSession });
        await flushPromises();

        expect(document.getElementById('myTotalVentas').textContent).toBe('1');
        expect(document.getElementById('myDeudoresList').textContent).toContain('Carlos');
        expect(document.getElementById('myVentasTableBody').querySelectorAll('tr')).toHaveLength(1);
    });

    test('stats-page loads statistics and renders counters, vendors, and sales table', async () => {
        document.body.innerHTML = `
            <div id="productosCounters"></div>
            <div id="productosDesglosadosCounters"></div>
            <div id="vendedoresDetail"></div>
            <table><tbody id="ventasTableBody"></tbody></table>
            <table><tbody id="donacionesTableBody"></tbody></table>
            <input id="filtroCliente" />
            <button id="btnClearFiltroCliente" class="hidden"></button>
            <select id="filtroVendedor"><option value="">Todos</option></select>
            <select id="filtroEntrega"><option value="">Todas</option></select>
            <select id="filtroPago"><option value="">Todos</option></select>
            <select id="filtroLimitVentas"><option value="10">10</option></select>
            <select id="ordenarVendedores"><option value="ventas-desc">Desc</option></select>
            <select id="filtroVendedorEspecifico"><option value="">Todos</option><optgroup id="optgroupVendedores"></optgroup></select>
            <span id="totalVentas"></span>
            <span id="userStatusFooter"></span>
        `;
        const api = {
            products: { list: jest.fn().mockResolvedValue({ data: [{ id: 10, tipo_pizza: 'Muzza', precio: 5000 }] }) },
            sales: {
                getStatistics: jest.fn().mockResolvedValue({
                    data: {
                        resumen: {
                            ventas_totales: 2,
                            productos_vendidos: [{ nombre: 'Muzza', cantidad: 2, precio: 5000 }],
                            productos_desglosados: [{ nombre: 'Muzza', cantidad: 2 }]
                        },
                        vendedores: [{
                            nombre: 'Leo',
                            cantidad: 2,
                            total: 10000,
                            pagado: 5000,
                            deuda: 5000,
                            productos_vendidos: [{ nombre: 'Muzza', cantidad: 2 }],
                            productos_desglosados: [{ nombre: 'Muzza', cantidad: 2 }],
                            deudores: [{ cliente: 'Ana', payment_method: 'efectivo', total: 5000 }]
                        }],
                        ventas: [{ id: 1, vendedor: 'Leo', cliente: 'Ana', total: 5000, estado: 'sin_pagar', payment_method: 'efectivo', tipo_entrega: 'retiro', items: [{ product_id: 10, cantidad: 1 }] }]
                    }
                }),
                listAll: jest.fn().mockResolvedValue({ data: [] })
            },
            donations: { list: jest.fn().mockResolvedValue({ data: [] }) }
        };
        const storage = { getPreference: jest.fn().mockReturnValue(10), setPreference: jest.fn() };
        const auth = { syncFooterStatus: jest.fn().mockResolvedValue(null) };

        initStatsPage({ api, storage, auth });
        await flushPromises();

        expect(document.getElementById('totalVentas').textContent).toBe('2');
        expect(document.getElementById('vendedoresDetail').textContent).toContain('Leo');
        expect(document.getElementById('ventasTableBody').querySelectorAll('tr')).toHaveLength(1);
    });

    test('admin-page bootstraps for superadmin and renders dashboard', async () => {
        document.body.innerHTML = `
            <span id="currentUser"></span>
            <span id="userStatusFooter"></span>
            <h1 id="sectionTitle"></h1>
            <div id="productosTableContainer"></div>
            <div id="vendedoresTableContainer"></div>
            <div id="usuariosTableContainer"></div>
            <div id="donacionesTableContainer"></div>
            <div id="auditoriaTableContainer"></div>
            <span id="dashTotalProductos"></span>
            <span id="dashTotalVendedores"></span>
        `;
        const api = {
            products: { list: jest.fn().mockResolvedValue({ data: [{ id: 1, tipo_pizza: 'Muzza', precio: 5000 }] }) },
            vendors: { list: jest.fn().mockResolvedValue({ data: [{ id: 1, nombre: 'Leo' }] }) },
            donations: { list: jest.fn().mockResolvedValue({ data: [] }) },
            users: { list: jest.fn().mockResolvedValue({ data: [{ id: 1, username: 'admin', rol: 'superadmin', activo: true }] }) },
            audit: { list: jest.fn().mockResolvedValue({ data: [] }) },
            data: { getConfig: jest.fn().mockResolvedValue({ data: { ventas_habilitadas: true } }) }
        };
        const auth = {
            requireAdmin: jest.fn().mockResolvedValue({ id: 1, username: 'admin', rol: 'superadmin' }),
            logout: jest.fn()
        };

        const page = initAdminPage({ api, auth });
        await flushPromises();

        expect(page.state.currentUser.username).toBe('admin');
        expect(document.getElementById('currentUser').textContent).toContain('admin');
    });
});
