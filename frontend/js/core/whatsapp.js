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

/**
 * Builds the exact WhatsApp confirmation message based on delivery type and payment status.
 * The payment reminder line is included ONLY when estado === 'sin_pagar'.
 */
export function buildWhatsAppMessage({ tipoEntrega, estado, fechaEntrega, lugarRetiro }) {
    const fecha = formatDeliveryDate(fechaEntrega);
    const lugar = String(lugarRetiro || '').trim() || 'la parroquia';
    const isUnpaid = String(estado || '').trim().toLowerCase() === 'sin_pagar';
    const isRetiro = String(tipoEntrega || '').trim().toLowerCase() === 'retiro';

    if (isRetiro) {
        const base = `Gracias por tu ayuda, podés retirar tu pedido el día ${fecha} en ${lugar}`;
        return isUnpaid
            ? `${base}\nRecordá por favor completar el pago de tu pedido para que podamos comprar los ingredientes necesarios`
            : base;
    }

    const base = `Gracias por tu ayuda, voy a estar coordinando con vos la entrega el día ${fecha}`;
    return isUnpaid
        ? `${base}\nRecordá por favor completar el pago para que podamos comprar los ingredientes necesarios`
        : base;
}

/**
 * Builds a safe https://wa.me URL with pre-filled encoded text.
 */
export function buildWhatsAppURL({ phone, message }) {
    const normalizedPhone = normalizeWhatsAppPhone(phone);
    const encoded = encodeURIComponent(message || '');
    return normalizedPhone
        ? `https://wa.me/${normalizedPhone}?text=${encoded}`
        : `https://wa.me/?text=${encoded}`;
}
