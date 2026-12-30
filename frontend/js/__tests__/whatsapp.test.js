import {
    buildDonationWhatsAppMessage,
    buildWhatsAppMessage,
    buildWhatsAppURL,
    formatDeliveryDate,
    normalizeWhatsAppPhone
} from '../core/whatsapp.js';
import { validateDonationInput } from '../core/validators.js';

describe('WhatsApp Confirmation Helper', () => {
    test('formats ISO dates to DD/MM/YYYY and preserves custom text', () => {
        expect(formatDeliveryDate('2026-07-18')).toBe('18/07/2026');
        expect(formatDeliveryDate('Sábado 18/07')).toBe('Sábado 18/07');
        expect(formatDeliveryDate('')).toBe('[fecha a confirmar]');
    });

    test('normalizes Argentine phone numbers with 549 prefix and handles empty phone', () => {
        expect(normalizeWhatsAppPhone('1155554444')).toBe('5491155554444');
        expect(normalizeWhatsAppPhone('011-5555-4444')).toBe('5491155554444');
        expect(normalizeWhatsAppPhone('5491155554444')).toBe('5491155554444');
        expect(normalizeWhatsAppPhone(0)).toBe('');
        expect(normalizeWhatsAppPhone('')).toBe('');
    });

    test('builds structured retiro message with items, amount, and payment reminder ONLY when sin_pagar', () => {
        // Arrange
        const baseOrder = {
            cliente: 'María',
            items: [{ nombre: 'Muzzarella', cantidad: 2, total: 10000 }],
            total: 10000,
            paymentMethod: 'efectivo',
            tipoEntrega: 'retiro',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        };

        // Act
        const unpaid = buildWhatsAppMessage({ ...baseOrder, estado: 'sin_pagar' });
        const paid = buildWhatsAppMessage({ ...baseOrder, estado: 'pagada' });

        // Assert
        expect(unpaid).toContain('¡Hola *María*!');
        expect(unpaid).toContain('*Resumen de tu pedido:*');
        expect(unpaid).toContain('• 2x Muzzarella');
        expect(unpaid).toContain('*Monto a pagar:*');
        expect(unpaid).toContain('*Método de pago:* Efectivo');
        expect(unpaid).toContain('Podés retirar tu pedido el día *18/07/2026* en *Parroquia San Juan*.');
        expect(unpaid).toContain('Recordá por favor completar el pago de tu pedido para que podamos comprar los ingredientes necesarios.');
        expect(unpaid).toContain('Podés transferirnos al alias: *ecos.esperanza*');
        expect(unpaid).toContain('A nombre de Leonardo Morabito');
        expect(unpaid).toContain('Cuenta en NaranjaX');
        expect(unpaid).toContain('Y compartime el comprobante, por favor.');

        expect(paid).toContain('*Total:*');
        expect(paid).not.toContain('Recordá por favor completar el pago');
        expect(paid).not.toContain('ecos.esperanza');
    });

    test('builds structured delivery message with payment reminder ONLY when sin_pagar', () => {
        // Arrange
        const baseOrder = {
            cliente: 'Carlos',
            items: [{ nombre: 'Napolitana', cantidad: 1, total: 6000 }],
            total: 6000,
            paymentMethod: 'transferencia',
            tipoEntrega: 'delivery',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        };

        // Act
        const unpaid = buildWhatsAppMessage({ ...baseOrder, estado: 'sin_pagar' });
        const paid = buildWhatsAppMessage({ ...baseOrder, estado: 'entregada' });

        // Assert
        expect(unpaid).toContain('• 1x Napolitana');
        expect(unpaid).toContain('*Método de pago:* Transferencia');
        expect(unpaid).toContain('Voy a estar coordinando con vos la entrega el día *18/07/2026*.');
        expect(unpaid).toContain('Recordá por favor completar el pago para que podamos comprar los ingredientes necesarios.');
        expect(paid).not.toContain('Recordá por favor completar el pago');
    });

    test('builds api.whatsapp.com URL with phone or contact-picker fallback', () => {
        expect(buildWhatsAppURL({ phone: '1155554444', message: 'Hola' }))
            .toBe('https://api.whatsapp.com/send?phone=5491155554444&text=Hola');
        expect(buildWhatsAppURL({ phone: 0, message: 'Hola' }))
            .toBe('https://api.whatsapp.com/send?text=Hola');
    });

    test('builds donation thank-you WhatsApp message with or without donor name', () => {
        // Arrange & Act
        const named = buildDonationWhatsAppMessage({
            nombre: 'Sofía',
            monto: 3500,
            paymentMethod: 'transferencia'
        });
        const anon = buildDonationWhatsAppMessage({
            nombre: '',
            monto: 1000,
            paymentMethod: 'efectivo'
        });

        // Assert
        expect(named).toContain('¡Hola *Sofía*!');
        expect(named).toContain('*Método de pago:* Transferencia');
        expect(named).toContain('*Donación recibida:*');
        expect(anon).toContain('¡Hola!');
        expect(anon).toContain('*Método de pago:* Efectivo');
    });

    test('validates donation inputs allowing optional name and phone', () => {
        expect(validateDonationInput({ monto: 2000, paymentMethod: 'efectivo' })).toBeNull();
        expect(validateDonationInput({ nombre: 'Ana', telefono: 1155554444, monto: 500, paymentMethod: 'transferencia' })).toBeNull();
        expect(validateDonationInput({ monto: 0, paymentMethod: 'efectivo' })).toBeTruthy();
        expect(validateDonationInput({ monto: 1000, paymentMethod: 'otro' })).toBeTruthy();
        expect(validateDonationInput({ monto: 1000, paymentMethod: 'efectivo', telefono: 5 })).toBeTruthy();
    });
});
