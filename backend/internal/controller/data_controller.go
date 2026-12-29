package controller

import (
	"net/http"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
)

// DataController handles initial bootstrap data and administrative reset endpoints.
type DataController struct {
	dataService service.DataService
}

// NewDataController constructs a DataController.
func NewDataController(dataService service.DataService) *DataController {
	return &DataController{dataService: dataService}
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

	logger.Info("Operational database cleared", map[string]interface{}{"actor": actor})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"status": "cleared"}, "Base de datos limpiada exitosamente")
}

// Health handles GET /api/v1/health.
func (c *DataController) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
