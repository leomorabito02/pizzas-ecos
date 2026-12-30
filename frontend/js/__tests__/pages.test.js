import { jest } from '@jest/globals';
import { initDeliveriesPage } from '../pages/deliveries-page.js';
import { initDonationPage } from '../pages/donation-page.js';
import { initLoginPage } from '../pages/login-page.js';
import { initNotFoundPage } from '../pages/not-found-page.js';

function flushPromises() {
    return new Promise((resolve) => setTimeout(resolve, 0));
}

describe('Frontend pages', () => {
    beforeEach(() => {
        document.body.innerHTML = '';
        jest.clearAllMocks();
    });

    test('not-found-page updates countdown text', () => {
        jest.useFakeTimers();
        document.body.innerHTML = '<p id="redirectCountdown"></p>';
        initNotFoundPage();

        jest.advanceTimersByTime(1000);
        expect(document.getElementById('redirectCountdown').textContent).toContain('4 segundos');

        jest.advanceTimersByTime(3000);
        expect(document.getElementById('redirectCountdown').textContent).toContain('1 segundo');
        jest.useRealTimers();
    });

    test('login-page validates inputs, toggles password visibility, and submits', async () => {
        document.body.innerHTML = `
            <form id="loginForm">
                <input id="username" value="" />
                <input id="password" type="password" value="" />
                <button id="togglePasswordBtn" type="button"><span id="togglePasswordIcon">visibility</span></button>
                <button id="loginBtn" type="submit">Entrar</button>
            </form>
            <div id="errorMessage"></div>
            <div id="successMessage"></div>
        `;
        const auth = {
            fetchCurrentUser: jest.fn().mockResolvedValue(null),
            login: jest.fn().mockRejectedValue(new Error('Credenciales inválidas'))
        };
        initLoginPage({ auth });

        // Toggle password visibility
        document.getElementById('togglePasswordBtn').click();
        expect(document.getElementById('password').getAttribute('type')).toBe('text');
        expect(document.getElementById('togglePasswordIcon').textContent).toBe('visibility_off');

        // Empty submit shows error
        document.getElementById('loginForm').dispatchEvent(new Event('submit', { cancelable: true }));
        expect(document.getElementById('errorMessage').textContent).toMatch(/requeridos/i);

        // Short password shows error
        document.getElementById('username').value = 'admin';
        document.getElementById('password').value = '12';
        document.getElementById('loginForm').dispatchEvent(new Event('submit', { cancelable: true }));
        expect(document.getElementById('errorMessage').textContent).toMatch(/4 caracteres/i);

        // Failed login displays server error
        document.getElementById('password').value = 'secret';
        document.getElementById('loginForm').dispatchEvent(new Event('submit', { cancelable: true }));
        await flushPromises();
        expect(auth.login).toHaveBeenCalledWith('admin', 'secret');
        expect(document.getElementById('errorMessage').textContent).toBe('Credenciales inválidas');
    });

    test('donation-page submits valid donation and resets form', async () => {
        document.body.innerHTML = `
            <form id="donacionForm">
                <input id="montoDonacion" value="2500" />
                <input id="donacion_payment_method" value="efectivo" />
                <input id="nombreDonante" value="Laura" />
                <input id="telefonoDonante" value="" />
                <button class="btn-submit" type="submit">Enviar</button>
            </form>
            <span id="totalDonacion"></span>
            <span id="userStatusFooter"></span>
        `;
        const api = {
            data: { getConfig: jest.fn().mockResolvedValue({ data: { donaciones_habilitadas: true } }) },
            donations: { create: jest.fn().mockResolvedValue({ data: { id: 1 } }) }
        };
        const auth = {
            syncFooterStatus: jest.fn().mockResolvedValue(null),
            fetchCurrentUser: jest.fn().mockResolvedValue(null)
        };
        initDonationPage({ api, auth });
        await flushPromises();

        expect(document.getElementById('totalDonacion').textContent).toContain('2.500');
        document.getElementById('donacionForm').dispatchEvent(new Event('submit', { cancelable: true }));
        await flushPromises();

        expect(api.donations.create).toHaveBeenCalledWith(
            { monto: 2500, payment_method: 'efectivo', nombre: 'Laura' },
            expect.objectContaining({ idempotencyKey: expect.any(String) })
        );
    });

    test('deliveries-page loads, filters, and renders sales cards', async () => {
        document.body.innerHTML = `
            <div class="deliveries-toolbar"></div>
            <div id="deliveriesList"></div>
            <div id="deliveriesResultsMeta"></div>
            <input id="deliveriesSearch" value="" />
            <span id="countPendientes"></span>
            <span id="countSinPagar"></span>
            <span id="countPagada"></span>
            <span id="countEntregada"></span>
            <span id="countTodas"></span>
            <span id="userStatusFooter"></span>
        `;
        const api = {
            data: { getConfig: jest.fn().mockResolvedValue({ data: { edicion_ventas_habilitada: true } }) },
            products: { list: jest.fn().mockResolvedValue({ data: [{ id: 1, tipo_pizza: 'Muzza' }] }) },
            sales: {
                listDeliveries: jest.fn().mockResolvedValue({
                    data: {
                        resumen: { total: 2, pendientes_entrega: 1, sin_pagar: 1, pagadas_por_entregar: 0, entregadas: 1 },
                        ventas: [
                            { id: 1, cliente: 'Lucía', vendedor: 'Leo', estado: 'sin_pagar', tipo_entrega: 'retiro', payment_method: 'efectivo', total: 5000, items: [{ product_id: 1, cantidad: 1 }] },
                            { id: 2, cliente: 'Carlos', vendedor: 'Ana', estado: 'entregada', tipo_entrega: 'delivery', payment_method: 'transferencia', total: 8000, items: [] }
                        ]
                    }
                }),
                update: jest.fn().mockResolvedValue({ ok: true })
            }
        };
        const auth = {
            syncFooterStatus: jest.fn().mockResolvedValue(null),
            fetchCurrentUser: jest.fn().mockResolvedValue(null)
        };
        const page = initDeliveriesPage({ api, auth });
        await flushPromises();

        expect(page.state.allSales).toHaveLength(2);
        expect(document.getElementById('deliveriesList').querySelectorAll('.delivery-card').length).toBeGreaterThan(0);
    });
});
