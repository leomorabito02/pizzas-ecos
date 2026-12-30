package controller

import (
	"net/http"
	"strconv"
	"strings"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// AuditController handles superadmin queries over the immutable audit log trail.
type AuditController struct {
	auditService service.AuditService
}

// NewAuditController constructs an AuditController.
func NewAuditController(auditService service.AuditService) *AuditController {
	return &AuditController{auditService: auditService}
}

// List handles GET /api/v1/audit-logs?usuario_id=&accion=&entidad=&limit=20&page=1.
func (c *AuditController) List(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	q := r.URL.Query()

	usuarioID, _ := strconv.Atoi(strings.TrimSpace(q.Get("usuario_id")))
	if usuarioID < 0 {
		usuarioID = 0
	}

	filter := domain.AuditLogFilter{
		UsuarioID: usuarioID,
		Accion:    strings.ToUpper(validator.SanitizeSearchQuery(q.Get("accion"), 80)),
		Entidad:   strings.ToLower(validator.SanitizeSearchQuery(q.Get("entidad"), 80)),
		Limit:     limit,
		Offset:    offset,
	}

	logs, err := c.auditService.ListLogs(r.Context(), filter)
	if err != nil {
		logger.Error("ListAuditLogs failed", "AUDIT_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener registros de auditoría")
		return
	}
	if logs == nil {
		logs = []domain.AuditLog{}
	}

	domain.WriteSuccess(w, http.StatusOK, logs, "Registros de auditoría obtenidos")
}
