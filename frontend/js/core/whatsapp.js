import { formatCurrency, formatEstado } from './dom.js';

/**
 * WhatsApp message formatting and wa.me URL builder for post-sale customer confirmation.
 */

const ISO_DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/;

/**
 * Formats YYYY-MM-DD dates into DD/MM/YYYY for Spanish messages, preserving custom text as-is.
 */
export function formatDeliveryDate(raw) {
    const trimmed = String(raw || '').trim();
    if (!trimmed) return '[fecha a confirmar]';
    const match = ISO_DATE_RE.exec(trimmed);
    if (match) {
        return `${match[3]}/${match[2]}/${match[1]}`;
    }
    return trimmed;
}

/**
 * Normalizes Argentine phone numbers for wa.me:
 * - Strips non-digits and leading zeros
 * - Prepends 549 if it does not already start with country code 54
 * - Returns '' when empty/0 (allowing WhatsApp contact picker fallback)
 */
export function normalizeWhatsAppPhone(rawPhone) {
    if (rawPhone === null || rawPhone === undefined) return '';
    const digits = String(rawPhone).replace(/\D/g, '').replace(/^0+/, '');
    if (!digits) return '';
    if (digits.startsWith('54')) return digits;
    return `549${digits}`;
}

function formatPaymentMethod(method) {
    const normalized = String(method || '').trim().toLowerCase();
    const map = {
        efectivo: 'Efectivo',
        transferencia: 'Transferencia',
        tarjeta: 'Tarjeta',
        qr: 'QR'
    };
    return map[normalized] || normalized;
}

function buildOrderItemLines(items) {
    if (!Array.isArray(items) || items.length === 0) return [];
    const lines = ['', '*Resumen de tu pedido:*'];
    items.forEach((item) => {
        const name = item.nombre || item.tipo_pizza || item.tipo || 'Producto';
        const qty = item.cantidad || 1;
        const subtotal = typeof item.total === 'number'
            ? item.total
            : (Number(item.precio) || 0) * qty;
        const pricePart = subtotal > 0 ? ` (${formatCurrency(subtotal)})` : '';
        lines.push(`• ${qty}x ${name}${pricePart}`);
    });
    return lines;
}

function computeOrderTotal(total, items) {
    if (typeof total === 'number') return total;
    if (!Array.isArray(items)) return 0;
    return items.reduce((sum, it) => sum + (Number(it.total) || 0), 0);
}

function buildPaymentDetailLines(computedTotal, isUnpaid, paymentMethod, estado) {
    const details = [];
    if (computedTotal > 0) {
        const label = isUnpaid ? '*Monto a pagar:*' : '*Total:*';
        details.push(`${label} ${formatCurrency(computedTotal)}`);
    }
    if (paymentMethod) {
        details.push(`*Método de pago:* ${formatPaymentMethod(paymentMethod)}`);
    }
    if (estado) {
        details.push(`*Estado:* ${formatEstado(estado)}`);
    }
    return details.length > 0 ? ['', ...details] : [];
}

/**
 * Builds a structured WhatsApp confirmation message including order items, total, payment info,
 * delivery details, and payment reminder ONLY when estado === 'sin_pagar'.
 */
export function buildWhatsAppMessage({
    cliente = '',
    items = [],
    total = null,
    paymentMethod = '',
    tipoEntrega,
    estado,
    fechaEntrega,
    lugarRetiro
}) {
    const fecha = formatDeliveryDate(fechaEntrega);
    const lugar = String(lugarRetiro || '').trim() || 'la parroquia';
    const isUnpaid = String(estado || '').trim().toLowerCase() === 'sin_pagar';
    const isRetiro = String(tipoEntrega || '').trim().toLowerCase() === 'retiro';
    const cleanCliente = String(cliente || '').trim();

    const greeting = cleanCliente ? `¡Hola *${cleanCliente}*! 👋` : '¡Hola! 👋';
    const computedTotal = computeOrderTotal(total, items);

    const lines = [
        greeting,
        'Gracias por ayudar al grupo Ecos de Esperanza a irse de misión!',
        ...buildOrderItemLines(items),
        ...buildPaymentDetailLines(computedTotal, isUnpaid, paymentMethod, estado),
        ''
    ];

    if (isRetiro) {
        lines.push(`Podés retirar tu pedido el día *${fecha}* en *${lugar}*.`);
        if (isUnpaid) {
            lines.push('Recordá por favor completar el pago de tu pedido para que podamos comprar los ingredientes necesarios.');
        }
    } else {
        lines.push(`Voy a estar coordinando con vos la entrega el día *${fecha}*.`);
        if (isUnpaid) {
            lines.push('Recordá por favor completar el pago para que podamos comprar los ingredientes necesarios.');
        }
    }

    if (isUnpaid) {
        lines.push(
            '',
            'Podés transferirnos al alias: *ecos.esperanza*',
            'A nombre de Leonardo Morabito',
            'Cuenta en NaranjaX',
            'Y compartime el comprobante, por favor.'
        );
    }

    return lines.join('\n');
}

/**
 * Builds a thank-you WhatsApp confirmation message for a completed donation.
 */
export function buildDonationWhatsAppMessage({ nombre = '', monto = 0, paymentMethod = '' }) {
    const cleanName = String(nombre || '').trim();
    const greeting = cleanName ? `¡Hola *${cleanName}*! 👋` : '¡Hola! 👋';
    const lines = [
        greeting,
        'Muchas gracias por ayudar al grupo *Ecos de Esperanza* a irse de misión!',
        '',
        `*Donación recibida:* ${formatCurrency(monto)}`
    ];
    if (paymentMethod) {
        lines.push(`*Método de pago:* ${formatPaymentMethod(paymentMethod)}`);
    }
    lines.push(
        '',
        'Tu aporte hace una gran diferencia. ¡Muchas gracias de corazón!'
    );
    return lines.join('\n');
}

/**
 * Builds a safe https://api.whatsapp.com/send URL with pre-filled UTF-8 encoded text
 * (avoids wa.me redirect bug that corrupts 4-byte UTF-8 emojis into replacement chars).
 */
export function buildWhatsAppURL({ phone, message }) {
    const normalizedPhone = normalizeWhatsAppPhone(phone);
    const encoded = encodeURIComponent(message || '');
    return normalizedPhone
        ? `https://api.whatsapp.com/send?phone=${normalizedPhone}&text=${encoded}`
        : `https://api.whatsapp.com/send?text=${encoded}`;
}
