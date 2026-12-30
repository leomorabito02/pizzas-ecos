package controller

import (
	"context"
	"net/http"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// DBPinger abstracts database readiness verification (*sql.DB implements this).
type DBPinger interface {
	PingContext(ctx context.Context) error
}

// DataController handles initial bootstrap data, event settings, and administrative reset endpoints.
type DataController struct {
	dataService service.DataService
	audit       *AuditRecorder
	dbPinger    DBPinger
}

// NewDataController constructs a DataController.
func NewDataController(dataService service.DataService) *DataController {
	return &DataController{dataService: dataService}
}

// WithAudit attaches an AuditRecorder to log config changes and database resets.
func (c *DataController) WithAudit(audit *AuditRecorder) *DataController {
	c.audit = audit
	return c
}

// WithDBPinger attaches a database pinger for readiness probes (/api/v1/health/ready).
func (c *DataController) WithDBPinger(pinger DBPinger) *DataController {
	c.dbPinger = pinger
	return c
}

// GetInitialData handles GET /api/v1/data.
func (c *DataController) GetInitialData(w http.ResponseWriter, r *http.Request) {
	data, err := c.dataService.GetInitialData(r.Context())
	if err != nil {
		logger.Error("GetInitialData failed", "DATA_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener datos")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, data, "")
}

// GetConfig handles GET /api/v1/config.
func (c *DataController) GetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := c.dataService.GetEventConfig(r.Context())
	if err != nil {
		logger.Error("GetConfig failed", "CONFIG_GET_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener configuración")
		return
	}

	domain.WriteSuccess(w, http.StatusOK, cfg, "")
}

// UpdateConfig handles PUT /api/v1/config (admin-only).
func (c *DataController) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateEventConfigRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateEventConfig(&req); !res.IsValid() {
		logger.Warn("UpdateConfig validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	cfg, err := c.dataService.UpdateEventConfig(r.Context(), &req)
	if err != nil {
		logger.Error("UpdateConfig failed", "CONFIG_UPDATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al guardar configuración")
		return
	}

	c.audit.Record(r, "CONFIG_UPDATE", "configuracion", "evento", map[string]interface{}{
		"fecha_entrega":             cfg.FechaEntrega,
		"lugar_retiro":              cfg.LugarRetiro,
		"ventas_habilitadas":        cfg.VentasHabilitadas,
		"edicion_ventas_habilitada": cfg.EdicionVentasHabilitada,
		"donaciones_habilitadas":    cfg.DonacionesHabilitadas,
		"mensaje_cierre":            cfg.MensajeCierre,
	}, "ok")
	logger.Info("Event config updated", map[string]interface{}{
		"fecha_entrega":             cfg.FechaEntrega,
		"lugar_retiro":              cfg.LugarRetiro,
		"ventas_habilitadas":        cfg.VentasHabilitadas,
		"edicion_ventas_habilitada": cfg.EdicionVentasHabilitada,
		"donaciones_habilitadas":    cfg.DonacionesHabilitadas,
	})
	domain.WriteSuccess(w, http.StatusOK, cfg, "Configuración guardada exitosamente")
}

// ClearDatabase handles POST /api/v1/limpiar-base-datos (admin-only).
func (c *DataController) ClearDatabase(w http.ResponseWriter, r *http.Request) {
	actor := "unknown"
	if claims, ok := middleware.AuthUserFromContext(r.Context()); ok {
		actor = claims.Username
	}

	if err := c.dataService.ClearDatabase(r.Context()); err != nil {
		logger.Error("ClearDatabase failed", "DATABASE_CLEAR_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al limpiar la base de datos")
		return
	}

	c.audit.Record(r, "CLEAR_DATABASE", "sistema", "operacional", map[string]interface{}{
		"actor": actor,
	}, "ok")
	logger.Info("Operational database cleared", map[string]interface{}{"actor": actor})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"status": "cleared"}, "Base de datos limpiada exitosamente")
}

// Health handles GET /api/v1/health (liveness probe).
func (c *DataController) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// HealthReady handles GET /api/v1/health/ready (readiness probe verifying DB connectivity).
func (c *DataController) HealthReady(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if c.dbPinger != nil {
		pingCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := c.dbPinger.PingContext(pingCtx); err != nil {
			logger.Error("Readiness probe DB ping failed", "HEALTH_DB_UNAVAILABLE", map[string]interface{}{"error": err.Error()})
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable","database":"down"}`))
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ready","database":"ok"}`))
}
