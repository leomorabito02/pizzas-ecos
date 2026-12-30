import {
    buildWhatsAppMessage,
    buildWhatsAppURL,
    formatDeliveryDate,
    normalizeWhatsAppPhone
} from '../core/whatsapp.js';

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

    test('builds retiro message with payment reminder ONLY when sin_pagar', () => {
        // Arrange & Act
        const unpaid = buildWhatsAppMessage({
            tipoEntrega: 'retiro',
            estado: 'sin_pagar',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        });
        const paid = buildWhatsAppMessage({
            tipoEntrega: 'retiro',
            estado: 'pagada',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        });

        // Assert
        expect(unpaid).toBe(
            'Gracias por tu ayuda, podés retirar tu pedido el día 18/07/2026 en Parroquia San Juan\n' +
            'Recordá por favor completar el pago de tu pedido para que podamos comprar los ingredientes necesarios'
        );
        expect(paid).toBe('Gracias por tu ayuda, podés retirar tu pedido el día 18/07/2026 en Parroquia San Juan');
    });

    test('builds delivery message with payment reminder ONLY when sin_pagar', () => {
        // Arrange & Act
        const unpaid = buildWhatsAppMessage({
            tipoEntrega: 'delivery',
            estado: 'sin_pagar',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        });
        const paid = buildWhatsAppMessage({
            tipoEntrega: 'delivery',
            estado: 'entregada',
            fechaEntrega: '2026-07-18',
            lugarRetiro: 'Parroquia San Juan'
        });

        // Assert
        expect(unpaid).toBe(
            'Gracias por tu ayuda, voy a estar coordinando con vos la entrega el día 18/07/2026\n' +
            'Recordá por favor completar el pago para que podamos comprar los ingredientes necesarios'
        );
        expect(paid).toBe('Gracias por tu ayuda, voy a estar coordinando con vos la entrega el día 18/07/2026');
    });

    test('builds wa.me URL with phone or contact-picker fallback', () => {
        expect(buildWhatsAppURL({ phone: '1155554444', message: 'Hola' }))
            .toBe('https://wa.me/5491155554444?text=Hola');
        expect(buildWhatsAppURL({ phone: 0, message: 'Hola' }))
            .toBe('https://wa.me/?text=Hola');
    });
});
