package controller

import (
	"net/http"
	"strconv"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/sanitizer"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// SaleController handles HTTP requests for sales and sales statistics.
type SaleController struct {
	saleService   service.SaleService
	audit         *AuditRecorder
	configReader  ConfigReader
	activeChecker middleware.ActiveUserChecker
}

// NewSaleController constructs a SaleController.
func NewSaleController(saleService service.SaleService) *SaleController {
	return &SaleController{saleService: saleService}
}

// WithAudit attaches an AuditRecorder to log sale creation and updates.
func (c *SaleController) WithAudit(audit *AuditRecorder) *SaleController {
	c.audit = audit
	return c
}

// WithConfigGuard attaches runtime feature-toggle enforcement with active-admin bypass.
func (c *SaleController) WithConfigGuard(reader ConfigReader, checker middleware.ActiveUserChecker) *SaleController {
	c.configReader = reader
	c.activeChecker = checker
	return c
}

// Create handles POST /api/v1/ventas.
func (c *SaleController) Create(w http.ResponseWriter, r *http.Request) {
	if !c.checkToggle(w, r, "ventas", "SALE_CREATE", "La carga de nuevas ventas se encuentra temporalmente deshabilitada") {
		return
	}

	var req domain.CreateSaleRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateCreateSale(&req); !res.IsValid() {
		logger.Warn("CreateSale validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	saleID, err := c.saleService.CreateSale(r.Context(), &req)
	if err != nil {
		logger.Error("CreateSale failed", "SALE_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al crear venta")
		return
	}

	c.audit.Record(r, "SALE_CREATE", "venta", strconv.Itoa(saleID), map[string]interface{}{
		"vendedor":       req.Vendedor,
		"estado":         req.Estado,
		"payment_method": req.PaymentMethod,
		"tipo_entrega":   req.TipoEntrega,
		"items_count":    len(req.Items),
	}, "ok")
	logger.Info("Sale created", map[string]interface{}{"venta_id": saleID})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": saleID}, "Venta creada")
}

// Update handles PUT /api/v1/ventas/{id}.
func (c *SaleController) Update(w http.ResponseWriter, r *http.Request) {
	saleID, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de venta inválido")
		return
	}

	if !c.checkToggle(w, r, "edicion", "SALE_UPDATE", "La edición de ventas y entregas se encuentra temporalmente deshabilitada") {
		return
	}

	var req domain.UpdateSaleRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateUpdateSale(&req); !res.IsValid() {
		logger.Warn("UpdateSale validation failed", map[string]interface{}{"venta_id": saleID, "errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	if err := c.saleService.UpdateSale(r.Context(), saleID, &req); err != nil {
		logger.Error("UpdateSale failed", "SALE_UPDATE_ERROR", map[string]interface{}{"venta_id": saleID, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar venta")
		return
	}

	details := map[string]interface{}{
		"estado":         req.Estado,
		"payment_method": req.PaymentMethod,
		"tipo_entrega":   req.TipoEntrega,
	}
	if req.VendedorID != nil {
		details["vendedor_id"] = *req.VendedorID
	}
	c.audit.Record(r, "SALE_UPDATE", "venta", strconv.Itoa(saleID), details, "ok")
	logger.Info("Sale updated", map[string]interface{}{"venta_id": saleID})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": saleID}, "Venta actualizada")
}

// GetStatistics handles GET /api/v1/ventas/estadisticas.
func (c *SaleController) GetStatistics(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	stats, err := c.saleService.GetStatistics(r.Context(), limit, offset)
	if err != nil {
		logger.Error("GetStatistics failed", "STATS_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener estadísticas")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, stats, "")
}

// ListAll handles GET /api/v1/ventas/todas?limit=10&page=1&vendedor=&cliente=.
func (c *SaleController) ListAll(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	vendedor := validator.SanitizeSearchQuery(r.URL.Query().Get("vendedor"), 100)
	cliente := validator.SanitizeSearchQuery(r.URL.Query().Get("cliente"), 100)

	ventas, err := c.saleService.GetAllSales(r.Context(), limit, offset, vendedor, cliente)
	if err != nil {
		logger.Error("ListAllSales failed", "SALES_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener ventas")
		return
	}
	if ventas == nil {
		ventas = []domain.VentaStats{}
	}

	domain.WriteSuccess(w, http.StatusOK, ventas, "")
}

// ListDeliveries handles GET /api/v1/ventas/entregas?q=&estado=&tipo_entrega=.
func (c *SaleController) ListDeliveries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	search := validator.SanitizeSearchQuery(q.Get("q"), 100)
	estado := sanitizer.Enum(validator.SanitizeSearchQuery(q.Get("estado"), 30))
	tipoEntrega := sanitizer.Enum(validator.SanitizeSearchQuery(q.Get("tipo_entrega"), 30))

	resp, err := c.saleService.GetDeliveries(r.Context(), search, estado, tipoEntrega)
	if err != nil {
		logger.Error("ListDeliveries failed", "DELIVERIES_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener entregas")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, resp, "")
}

// GetByID handles GET /api/v1/ventas/{id}?vendedor_id={id}.
func (c *SaleController) GetByID(w http.ResponseWriter, r *http.Request) {
	saleID, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de venta inválido")
		return
	}

	vendedorID := 0
	if raw := r.URL.Query().Get("vendedor_id"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			domain.WriteError(w, domain.APIErrBadRequest, "vendedor_id inválido")
			return
		}
		vendedorID = parsed
	}

	venta, err := c.saleService.GetSaleByID(r.Context(), saleID, vendedorID)
	if err != nil {
		logger.Warn("GetSaleByID failed", map[string]interface{}{"venta_id": saleID, "error": err.Error()})
		writeServiceError(w, err, "Error al obtener la venta")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, venta, "")
}

// GetByVendor handles GET /api/v1/ventas/vendedor?vendedor_id={id}&limit=10&page=1&cliente=.
func (c *SaleController) GetByVendor(w http.ResponseWriter, r *http.Request) {
	vendedorID, err := strconv.Atoi(r.URL.Query().Get("vendedor_id"))
	if err != nil || vendedorID <= 0 {
		domain.WriteError(w, domain.APIErrBadRequest, "vendedor_id inválido o faltante")
		return
	}

	limit, offset := parsePagination(r)
	cliente := validator.SanitizeSearchQuery(r.URL.Query().Get("cliente"), 100)
	dashboard, err := c.saleService.GetVendorDashboard(r.Context(), vendedorID, limit, offset, cliente)
	if err != nil {
		logger.Error("GetByVendor failed", "VENDOR_DASHBOARD_ERROR", map[string]interface{}{"vendedor_id": vendedorID, "error": err.Error()})
		writeServiceError(w, err, "Error al obtener ventas del vendedor")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, dashboard, "")
}

func (c *SaleController) checkToggle(w http.ResponseWriter, r *http.Request, toggle, action, fallbackMsg string) bool {
	if c.configReader == nil || isAdminBypass(r, c.activeChecker) {
		return true
	}
	cfg, err := c.configReader.GetEventConfig(r.Context())
	if err != nil {
		logger.Error("Feature toggle config check failed", "CONFIG_CHECK_ERROR", map[string]interface{}{"toggle": toggle, "error": err.Error()})
		return true
	}
	enabled := true
	switch toggle {
	case "ventas":
		enabled = cfg.VentasHabilitadas
	case "edicion":
		enabled = cfg.EdicionVentasHabilitada
	}
	if enabled {
		return true
	}
	msg := resolveClosureMessage(cfg.MensajeCierre, fallbackMsg)
	c.audit.Record(r, action, "venta", r.PathValue("id"), map[string]interface{}{
		"reason": "feature_toggle_disabled",
		"toggle": toggle,
	}, "blocked")
	domain.WriteError(w, domain.APIErrForbidden, msg)
	return false
}
