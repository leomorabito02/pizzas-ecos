const REDIRECT_SECONDS = 5;

export function initNotFoundPage() {
    const countdownEl = document.getElementById('redirectCountdown');
    let remaining = REDIRECT_SECONDS;

    const timer = setInterval(() => {
        remaining -= 1;
        if (countdownEl) {
            countdownEl.textContent = remaining > 0
                ? `Redirigiendo al inicio en ${remaining} ${remaining === 1 ? 'segundo' : 'segundos'}...`
                : 'Redirigiendo...';
        }
        if (remaining <= 0) {
            clearInterval(timer);
            window.location.replace('/index.html');
        }
    }, 1000);
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initNotFoundPage());
}
