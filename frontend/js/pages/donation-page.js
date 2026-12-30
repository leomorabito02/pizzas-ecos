import { createAppContainer } from '../core/container.js';
import { AuthService } from '../core/auth-service.js';
import { formatCurrency, generateIdempotencyKey, preventActiveNavReload, renderClosureBanner } from '../core/dom.js';
import { validateDonationInput } from '../core/validators.js';
import { buildDonationWhatsAppMessage, buildWhatsAppURL, normalizeWhatsAppPhone } from '../core/whatsapp.js';
import { setButtonLoading, showToast } from '../ui/feedback.js';

export function initDonationPage(container = createAppContainer()) {
    const { api, auth } = container;

    const form = document.getElementById('donacionForm');
    const montoInput = document.getElementById('montoDonacion');
    const paymentInput = document.getElementById('donacion_payment_method');
    const chipsContainer = document.getElementById('chips-donacion-pago');
    const nombreInput = document.getElementById('nombreDonante');
    const telefonoInput = document.getElementById('telefonoDonante');
    const totalEl = document.getElementById('totalDonacion');
    const submitBtn = document.querySelector('.btn-submit');
    const footerBadge = document.getElementById('userStatusFooter');

    const modal = document.getElementById('modalDonacionConfirmacion');
    const waPreview = document.getElementById('waDonacionPreview');
    const waPhoneHint = document.getElementById('waDonacionPhoneHint');
    const btnWhatsapp = document.getElementById('btnEnviarWhatsappDonacion');
    const btnCloseModal = document.getElementById('btnCerrarModalDonacion');

    let isSubmitting = false;
    let pendingIdempotencyKey = null;
    let donationsDisabled = false;
    let closureMessage = 'La carga de donaciones se encuentra temporalmente deshabilitada.';

    function applyDonationsAvailability(cfg = {}, user = null) {
        const enabled = cfg.donaciones_habilitadas !== false;
        const isAdmin = Boolean(user && AuthService.isAdminRole(user.rol));
        const customMsg = (cfg.mensaje_cierre || '').trim();
        closureMessage = customMsg || 'La carga de donaciones se encuentra temporalmente deshabilitada.';
        donationsDisabled = !enabled && !isAdmin;

        if (submitBtn) {
            submitBtn.disabled = donationsDisabled;
        }

        if (!enabled) {
            renderClosureBanner(form, {
                visible: true,
                isAdminBypass: isAdmin,
                title: isAdmin
                    ? 'Carga de donaciones pausada para el público'
                    : 'Carga de donaciones temporalmente pausada',
                message: isAdmin
                    ? 'Podés seguir registrando donaciones porque tenés una sesión de administrador activa.'
                    : closureMessage
            });
        } else {
            renderClosureBanner(form, { visible: false });
        }
    }

    function updateDisplayedTotal() {
        const val = Number.parseFloat(montoInput?.value) || 0;
        if (totalEl) {
            totalEl.textContent = formatCurrency(Math.max(val, 0));
        }
    }

    function closeModal() {
        modal?.classList.add('hidden');
    }

    function openWhatsAppModal({ nombre, monto, paymentMethod, telefono }) {
        if (!modal) return;
        const message = buildDonationWhatsAppMessage({ nombre, monto, paymentMethod });
        const url = buildWhatsAppURL({ phone: telefono, message });
        const normalized = normalizeWhatsAppPhone(telefono);

        if (waPreview) waPreview.textContent = message;
        if (btnWhatsapp) btnWhatsapp.setAttribute('href', url);
        if (waPhoneHint) waPhoneHint.textContent = `Se abrirá WhatsApp para +${normalized}.`;
        modal.classList.remove('hidden');
    }

    montoInput?.addEventListener('input', () => {
        pendingIdempotencyKey = null;
        updateDisplayedTotal();
    });

    chipsContainer?.addEventListener('click', (e) => {
        const btn = e.target.closest('.chip-btn');
        if (!btn) return;
        chipsContainer.querySelectorAll('.chip-btn').forEach((b) => b.classList.remove('selected'));
        btn.classList.add('selected');
        if (paymentInput) paymentInput.value = btn.dataset.value || '';
    });

    btnCloseModal?.addEventListener('click', closeModal);
    modal?.addEventListener('click', (e) => {
        if (e.target === modal) closeModal();
    });

    function resetDonationForm() {
        form.reset();
        if (paymentInput) paymentInput.value = '';
        chipsContainer?.querySelectorAll('.chip-btn').forEach((b) => b.classList.remove('selected'));
        updateDisplayedTotal();
    }

    function readDonationFormValues() {
        const rawPhone = (telefonoInput?.value || '').replace(/\D/g, '');
        return {
            monto: Number.parseFloat(montoInput?.value),
            paymentMethod: (paymentInput?.value || '').trim(),
            nombre: (nombreInput?.value || '').trim(),
            telefono: rawPhone ? Number.parseInt(rawPhone, 10) || 0 : 0
        };
    }

    async function handleDonationSubmit(e) {
        e.preventDefault();
        if (isSubmitting) return;
        if (donationsDisabled) {
            showToast(closureMessage, 'warning');
            return;
        }

        const { monto, paymentMethod, nombre, telefono } = readDonationFormValues();
        const validationErr = validateDonationInput({ monto, paymentMethod, nombre, telefono });
        if (validationErr) {
            showToast(validationErr, 'warning');
            return;
        }

        const payload = {
            monto,
            payment_method: paymentMethod,
            ...(nombre ? { nombre } : {}),
            ...(telefono > 0 ? { telefono } : {})
        };

        isSubmitting = true;
        pendingIdempotencyKey = pendingIdempotencyKey || generateIdempotencyKey();
        setButtonLoading(submitBtn, true);

        try {
            await api.donations.create(payload, { idempotencyKey: pendingIdempotencyKey });
            pendingIdempotencyKey = null;
            showToast('Donación registrada exitosamente', 'success');
            if (telefono > 0) {
                openWhatsAppModal({ nombre, monto, paymentMethod, telefono });
            }
            resetDonationForm();
        } catch (err) {
            if (err.status === 403) {
                applyDonationsAvailability({ donaciones_habilitadas: false, mensaje_cierre: err.message }, null);
            }
            showToast(err.message || 'Error al guardar la donación', 'error');
        } finally {
            isSubmitting = false;
            setButtonLoading(submitBtn, false);
            if (submitBtn && donationsDisabled) submitBtn.disabled = true;
        }
    }

    form?.addEventListener('submit', handleDonationSubmit);

    async function loadDonationAccess() {
        try {
            const [cfgResp, currentUser] = await Promise.all([
                api.data.getConfig({ bypassCache: true }).catch(() => null),
                footerBadge ? auth.syncFooterStatus(footerBadge) : auth.fetchCurrentUser()
            ]);
            const cfg = cfgResp?.data || cfgResp || {};
            applyDonationsAvailability(cfg, currentUser);
        } catch {
            // Keep default enabled state if config check transiently fails; backend remains source of truth.
        }
    }

    updateDisplayedTotal();
    preventActiveNavReload();
    void loadDonationAccess();
}

if (typeof document !== 'undefined' && !window.__ECOS_TEST__) {
    document.addEventListener('DOMContentLoaded', () => initDonationPage());
}
