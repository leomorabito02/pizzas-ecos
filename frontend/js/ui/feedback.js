import { el } from '../core/dom.js';

/**
 * Displays a non-blocking toast notification using safe textContent.
 */
export function showToast(text, type = 'info', durationMs = 3500) {
    let container = document.getElementById('messageContainer');
    if (!container) {
        container = el('div', { id: 'messageContainer', role: 'status', 'aria-live': 'polite' });
        document.body.appendChild(container);
    }

    const allowedTypes = new Set(['success', 'error', 'warning', 'info']);
    const safeType = allowedTypes.has(type) ? type : 'info';

    const toast = el('div', {
        className: `ecos-toast ecos-toast--${safeType}`,
        text
    });
    container.appendChild(toast);

    setTimeout(() => {
        toast.remove();
    }, durationMs);
}

/**
 * Toggles loading state on a submit button to prevent double-submissions.
 */
export function setButtonLoading(btn, isLoading, loadingText = null) {
    if (!btn) return;
    btn.disabled = isLoading;

    const textEl = btn.querySelector('.btn-text');
    const spinnerEl = btn.querySelector('.btn-spinner');

    if (textEl && spinnerEl) {
        textEl.classList.toggle('hidden', isLoading);
        spinnerEl.classList.toggle('hidden', !isLoading);
        return;
    }

    if (isLoading) {
        if (!btn.dataset.originalText) {
            btn.dataset.originalText = btn.textContent;
        }
        if (loadingText) {
            btn.textContent = loadingText;
        }
    } else if (btn.dataset.originalText) {
        btn.textContent = btn.dataset.originalText;
    }
}
