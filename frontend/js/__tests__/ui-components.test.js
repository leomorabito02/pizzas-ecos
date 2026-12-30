import { jest } from '@jest/globals';
import { setButtonLoading, showToast } from '../ui/feedback.js';
import {
    renderPosSkeletons,
    renderStatCardsSkeletons,
    renderTableBlockSkeleton,
    renderTableRowsSkeletons,
    renderVendorCardsSkeletons
} from '../ui/skeletons.js';

describe('UI feedback', () => {
    beforeEach(() => {
        document.body.innerHTML = '';
        jest.useFakeTimers();
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('showToast renders safe toast and removes it after duration', () => {
        showToast('Guardado OK', 'success', 1000);
        const toast = document.querySelector('.ecos-toast--success');
        expect(toast).not.toBeNull();
        expect(toast.textContent).toBe('Guardado OK');

        jest.advanceTimersByTime(1000);
        expect(document.querySelector('.ecos-toast')).toBeNull();
    });

    test('showToast falls back to info class for unknown type', () => {
        showToast('Mensaje', 'invalid-type', 500);
        expect(document.querySelector('.ecos-toast--info')).not.toBeNull();
    });

    test('setButtonLoading toggles spinner mode and text fallback mode', () => {
        const btnWithSpinner = document.createElement('button');
        btnWithSpinner.innerHTML = '<span class="btn-text">Guardar</span><span class="btn-spinner hidden"></span>';
        setButtonLoading(btnWithSpinner, true);
        expect(btnWithSpinner.disabled).toBe(true);
        expect(btnWithSpinner.querySelector('.btn-text').classList.contains('hidden')).toBe(true);
        expect(btnWithSpinner.querySelector('.btn-spinner').classList.contains('hidden')).toBe(false);

        setButtonLoading(btnWithSpinner, false);
        expect(btnWithSpinner.disabled).toBe(false);

        const plainBtn = document.createElement('button');
        plainBtn.textContent = 'Enviar';
        setButtonLoading(plainBtn, true, 'Enviando...');
        expect(plainBtn.textContent).toBe('Enviando...');
        setButtonLoading(plainBtn, false);
        expect(plainBtn.textContent).toBe('Enviar');
    });
});

describe('UI skeletons', () => {
    test('renders expected skeleton counts', () => {
        const div = document.createElement('div');
        renderPosSkeletons(div, 3);
        expect(div.querySelectorAll('.skeleton-pos-card')).toHaveLength(3);

        renderStatCardsSkeletons(div, 4);
        expect(div.querySelectorAll('.skeleton-stat-card')).toHaveLength(4);

        renderVendorCardsSkeletons(div, 2);
        expect(div.querySelectorAll('.skeleton-vendor-card')).toHaveLength(2);

        const tbody = document.createElement('tbody');
        renderTableRowsSkeletons(tbody, 3, 5);
        expect(tbody.querySelectorAll('tr')).toHaveLength(3);
        expect(tbody.querySelectorAll('td')).toHaveLength(15);

        renderTableBlockSkeleton(div, 2, 4);
        expect(div.querySelectorAll('table tbody tr')).toHaveLength(2);
    });
});
