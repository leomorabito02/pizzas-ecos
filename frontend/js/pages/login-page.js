import { createAppContainer } from '../core/container.js';
import { preventActiveNavReload } from '../core/dom.js';
import { setButtonLoading } from '../ui/feedback.js';

export function initLoginPage(container = createAppContainer()) {
    const { auth } = container;

    const loginForm = document.getElementById('loginForm');
    const loginBtn = document.getElementById('loginBtn');
    const errorMsg = document.getElementById('errorMessage');
    const successMsg = document.getElementById('successMessage');
    const usernameInput = document.getElementById('username');
    const passwordInput = document.getElementById('password');
    const toggleBtn = document.getElementById('togglePasswordBtn');
    const toggleIcon = document.getElementById('togglePasswordIcon');

    let isSubmitting = false;

    function showError(message) {
        if (!errorMsg) return;
        errorMsg.textContent = message;
        errorMsg.classList.add('show');
    }

    function showSuccess(message) {
        if (!successMsg) return;
        successMsg.textContent = message;
        successMsg.classList.add('show');
    }

    // Redirect immediately if a valid HttpOnly admin/superadmin session is already active.
    auth.fetchCurrentUser().then((user) => {
        if (user && (user.rol === 'admin' || user.rol === 'superadmin')) {
            window.location.href = 'admin.html';
        }
    });

    toggleBtn?.addEventListener('click', () => {
        if (!passwordInput) return;
        const isPassword = passwordInput.getAttribute('type') === 'password';
        passwordInput.setAttribute('type', isPassword ? 'text' : 'password');
        if (toggleIcon) {
            toggleIcon.textContent = isPassword ? 'visibility_off' : 'visibility';
        }
    });

    loginForm?.addEventListener('submit', async (e) => {
        e.preventDefault();
        if (isSubmitting) return;

        errorMsg?.classList.remove('show');
        successMsg?.classList.remove('show');

        const username = (usernameInput?.value || '').trim();
        const password = passwordInput?.value || '';

        if (!username || !password) {
            showError('Usuario y contraseña son requeridos');
            return;
        }
        if (password.length < 4) {
            showError('La contraseña debe tener al menos 4 caracteres');
            return;
        }

        isSubmitting = true;
        setButtonLoading(loginBtn, true, 'Autenticando...');

        try {
            const user = await auth.login(username, password);
            if (!user) {
                showError('Respuesta inválida del servidor.');
                return;
            }
            showSuccess('¡Sesión iniciada correctamente!');
            setTimeout(() => {
                window.location.href = 'admin.html';
            }, 600);
        } catch (err) {
            showError(err.message || 'Credenciales inválidas');
        } finally {
            isSubmitting = false;
            setButtonLoading(loginBtn, false);
        }
    });

    usernameInput?.focus();
    preventActiveNavReload();
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initLoginPage());
}
