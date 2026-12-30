/**
 * Client-side UX validators mirrored from backend/internal/validator/validator.go.
 * Backend remains the authoritative source of truth.
 */
export function validateSaleInput({ vendedor, cliente, telefono, items, paymentMethod, estado, tipoEntrega }) {
    if (!items || items.length === 0) {
        return 'Agrega al menos un producto';
    }
    if (!vendedor || !cliente || !paymentMethod || !estado || !tipoEntrega) {
        return 'Debes completar todos los campos obligatorios: Datos del vendedor, cliente, método de pago, estado y tipo de entrega.';
    }
    if (cliente.trim().length < 2 || cliente.trim().length > 100) {
        return 'El nombre del cliente debe tener entre 2 y 100 caracteres.';
    }
    if (telefono && telefono !== 0 && (telefono < 10 || telefono > 999999999999999)) {
        return 'El teléfono debe tener entre 2 y 15 dígitos.';
    }
    return null;
}

export function validateProductInput({ tipo_pizza, descripcion = '', precio, es_combo = false, componentes = [] }) {
    const name = String(tipo_pizza || '').trim();
    if (name.length < 2 || name.length > 50) {
        return 'El nombre del producto debe tener entre 2 y 50 caracteres.';
    }
    if (String(descripcion).trim().length > 200) {
        return 'La descripción no puede superar los 200 caracteres.';
    }
    if (!Number.isFinite(precio) || precio <= 0 || precio > 1_000_000) {
        return 'El precio debe ser mayor a 0.';
    }
    if (es_combo && (!Array.isArray(componentes) || componentes.length === 0)) {
        return 'Un combo debe tener al menos un producto.';
    }
    return null;
}

export function validateVendorInput(nombre) {
    const clean = String(nombre || '').trim();
    if (clean.length < 2 || clean.length > 100) {
        return 'El nombre del vendedor debe tener entre 2 y 100 caracteres.';
    }
    return null;
}

export function validateUserInput({ username, password, requirePassword = true }) {
    const user = String(username || '').trim();
    if (user.length < 3 || user.length > 100) {
        return 'El usuario debe tener entre 3 y 100 caracteres.';
    }
    if (/\s/.test(user)) {
        return 'El usuario no puede contener espacios.';
    }
    if (requirePassword || (password && password.length > 0)) {
        if (!password || password.length < 8) {
            return 'La contraseña debe tener al menos 8 caracteres.';
        }
        if (new TextEncoder().encode(password).length > 72) {
            return 'La contraseña excede el tamaño máximo permitido.';
        }
    }
    return null;
}

export function validateDonationInput({ monto, paymentMethod, nombre = '', telefono = 0 }) {
    if (!Number.isFinite(monto) || monto <= 0 || monto > 10_000_000) {
        return 'Ingresá un monto válido mayor a 0.';
    }
    if (paymentMethod !== 'efectivo' && paymentMethod !== 'transferencia') {
        return 'Seleccioná un método de pago.';
    }
    if (String(nombre || '').trim().length > 100) {
        return 'El nombre no puede superar los 100 caracteres.';
    }
    if (telefono && telefono !== 0 && (telefono < 10 || telefono > 999999999999999)) {
        return 'El teléfono debe tener entre 2 y 15 dígitos.';
    }
    return null;
}
