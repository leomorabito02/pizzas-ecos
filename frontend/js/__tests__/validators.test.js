import { TextEncoder } from 'node:util';
import {
    validateDonationInput,
    validateProductInput,
    validateSaleInput,
    validateUserInput,
    validateVendorInput
} from '../core/validators.js';

globalThis.TextEncoder ??= TextEncoder;

describe('validators', () => {
    describe('validateSaleInput', () => {
        test('accepts valid sale input', () => {
            const err = validateSaleInput({
                vendedor: 'Juan',
                cliente: 'María García',
                telefono: 1123456789,
                items: [{ product_id: 1, cantidad: 2 }],
                paymentMethod: 'efectivo',
                estado: 'pagada',
                tipoEntrega: 'retiro'
            });
            expect(err).toBeNull();
        });

        test('rejects empty items, missing fields, short client name, and invalid phone', () => {
            expect(validateSaleInput({ items: [] })).toMatch(/producto/i);
            expect(validateSaleInput({ items: [{ product_id: 1 }], vendedor: 'Juan' })).toMatch(/obligatorios/i);
            expect(validateSaleInput({
                vendedor: 'Juan',
                cliente: 'A',
                items: [{ product_id: 1 }],
                paymentMethod: 'efectivo',
                estado: 'pagada',
                tipoEntrega: 'retiro'
            })).toMatch(/2 y 100/);
            expect(validateSaleInput({
                vendedor: 'Juan',
                cliente: 'María',
                telefono: 5,
                items: [{ product_id: 1 }],
                paymentMethod: 'efectivo',
                estado: 'pagada',
                tipoEntrega: 'retiro'
            })).toMatch(/teléfono/i);
        });
    });

    describe('validateProductInput', () => {
        test('accepts valid product and combo', () => {
            expect(validateProductInput({ tipo_pizza: 'Muzza', descripcion: 'Clásica', precio: 5000 })).toBeNull();
            expect(validateProductInput({
                tipo_pizza: 'Combo 2x',
                precio: 9000,
                es_combo: true,
                componentes: [{ producto_id: 1, cantidad: 2 }]
            })).toBeNull();
        });

        test('rejects invalid name, description, price, and empty combo', () => {
            expect(validateProductInput({ tipo_pizza: 'A', precio: 100 })).toMatch(/2 y 50/);
            expect(validateProductInput({ tipo_pizza: 'Muzza', descripcion: 'x'.repeat(201), precio: 100 })).toMatch(/200/);
            expect(validateProductInput({ tipo_pizza: 'Muzza', precio: 0 })).toMatch(/mayor a 0/);
            expect(validateProductInput({ tipo_pizza: 'Combo', precio: 100, es_combo: true, componentes: [] })).toMatch(/al menos un producto/);
        });
    });

    describe('validateVendorInput', () => {
        test('validates length bounds', () => {
            expect(validateVendorInput('Ana Pérez')).toBeNull();
            expect(validateVendorInput('A')).toMatch(/2 y 100/);
            expect(validateVendorInput('a'.repeat(101))).toMatch(/2 y 100/);
        });
    });

    describe('validateUserInput', () => {
        test('accepts valid create and optional-password update', () => {
            expect(validateUserInput({ username: 'admin01', password: 'Password1!', requirePassword: true })).toBeNull();
            expect(validateUserInput({ username: 'admin01', password: '', requirePassword: false })).toBeNull();
        });

        test('rejects short username, whitespace, short password, and >72 byte password', () => {
            expect(validateUserInput({ username: 'ab', password: 'Password1!' })).toMatch(/3 y 100/);
            expect(validateUserInput({ username: 'ab cd', password: 'Password1!' })).toMatch(/espacios/);
            expect(validateUserInput({ username: 'admin01', password: '123' })).toMatch(/8 caracteres/);
            expect(validateUserInput({ username: 'admin01', password: 'a'.repeat(73) })).toMatch(/máximo/);
        });
    });

    describe('validateDonationInput', () => {
        test('accepts anonymous and named donations', () => {
            expect(validateDonationInput({ monto: 2000, paymentMethod: 'efectivo' })).toBeNull();
            expect(validateDonationInput({ monto: 2000, paymentMethod: 'transferencia', nombre: 'Lucía', telefono: 1122334455 })).toBeNull();
        });

        test('rejects invalid amount, payment method, name, and phone', () => {
            expect(validateDonationInput({ monto: 0, paymentMethod: 'efectivo' })).toMatch(/monto/i);
            expect(validateDonationInput({ monto: 1000, paymentMethod: 'crypto' })).toMatch(/método de pago/i);
            expect(validateDonationInput({ monto: 1000, paymentMethod: 'efectivo', nombre: 'x'.repeat(101) })).toMatch(/100/);
            expect(validateDonationInput({ monto: 1000, paymentMethod: 'efectivo', telefono: 5 })).toMatch(/teléfono/i);
        });
    });
});
