package controller

import (
	"net/http"
	"strconv"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// DonationController handles HTTP requests for monetary donations.
type DonationController struct {
	donationService service.DonationService
	audit           *AuditRecorder
	configReader    ConfigReader
	activeChecker   middleware.ActiveUserChecker
}

// NewDonationController constructs a DonationController.
func NewDonationController(donationService service.DonationService) *DonationController {
	return &DonationController{donationService: donationService}
}

// WithAudit attaches an AuditRecorder to log donation creation and deletion.
func (c *DonationController) WithAudit(audit *AuditRecorder) *DonationController {
	c.audit = audit
	return c
}

// WithConfigGuard attaches runtime feature-toggle enforcement with active-admin bypass.
func (c *DonationController) WithConfigGuard(reader ConfigReader, checker middleware.ActiveUserChecker) *DonationController {
	c.configReader = reader
	c.activeChecker = checker
	return c
}

// Create handles POST /api/v1/donaciones.
func (c *DonationController) Create(w http.ResponseWriter, r *http.Request) {
	if c.configReader != nil && !isAdminBypass(r, c.activeChecker) {
		cfg, err := c.configReader.GetEventConfig(r.Context())
		if err != nil {
			logger.Error("Feature toggle config check failed", "CONFIG_CHECK_ERROR", map[string]interface{}{"toggle": "donaciones", "error": err.Error()})
		} else if !cfg.DonacionesHabilitadas {
			msg := resolveClosureMessage(cfg.MensajeCierre, "La carga de donaciones se encuentra temporalmente deshabilitada")
			c.audit.Record(r, "DONATION_CREATE", "donacion", "", map[string]interface{}{
				"reason": "feature_toggle_disabled",
				"toggle": "donaciones",
			}, "blocked")
			domain.WriteError(w, domain.APIErrForbidden, msg)
			return
		}
	}

	var req domain.CreateDonationRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateCreateDonation(&req); !res.IsValid() {
		logger.Warn("CreateDonation validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	id, err := c.donationService.CreateDonation(r.Context(), &req)
	if err != nil {
		logger.Error("CreateDonation failed", "DONATION_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al registrar donación")
		return
	}

	c.audit.Record(r, "DONATION_CREATE", "donacion", strconv.Itoa(id), map[string]interface{}{
		"monto":          req.Monto,
		"payment_method": req.PaymentMethod,
		"con_nombre":     req.Nombre != "",
	}, "ok")
	logger.Info("Donation created", map[string]interface{}{"donacion_id": id, "monto": req.Monto})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": id}, "Donación registrada")
}

// List handles GET /api/v1/donaciones.
func (c *DonationController) List(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	list, err := c.donationService.ListDonations(r.Context(), limit, offset)
	if err != nil {
		logger.Error("ListDonations failed", "DONATIONS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener donaciones")
		return
	}
	if list == nil {
		list = []domain.Donacion{}
	}
	domain.WriteSuccess(w, http.StatusOK, list, "")
}

// Delete handles DELETE /api/v1/donaciones/{id} (admin-only).
func (c *DonationController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de donación inválido")
		return
	}

	if err := c.donationService.DeleteDonation(r.Context(), id); err != nil {
		logger.Warn("DeleteDonation failed", map[string]interface{}{"donacion_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al eliminar donación")
		return
	}

	c.audit.Record(r, "DONATION_DELETE", "donacion", strconv.Itoa(id), nil, "ok")
	logger.Info("Donation deleted", map[string]interface{}{"donacion_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Donación eliminada")
}
