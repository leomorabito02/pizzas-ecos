package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// AuditRecorder bridges HTTP request metadata with AuditService for consistent audit entries.
type AuditRecorder struct {
	auditService   service.AuditService
	trustedProxies []netip.Prefix
}

// NewAuditRecorder constructs an AuditRecorder.
func NewAuditRecorder(auditService service.AuditService, trustedProxies []netip.Prefix) *AuditRecorder {
	return &AuditRecorder{
		auditService:   auditService,
		trustedProxies: trustedProxies,
	}
}

// Record stores an audit log inferring the actor from authenticated JWT claims when present.
func (a *AuditRecorder) Record(r *http.Request, action, entity, entityID string, details map[string]interface{}, result string) {
	if a == nil || a.auditService == nil {
		return
	}

	var userID *int
	username := "publico"
	rol := "publico"
	if claims, ok := middleware.AuthUserFromContext(r.Context()); ok {
		if claims.UserID > 0 {
			uid := claims.UserID
			userID = &uid
		}
		if claims.Username != "" {
			username = claims.Username
		}
		if claims.Rol != "" {
			rol = claims.Rol
		}
	}

	a.RecordWithActor(r, userID, username, rol, action, entity, entityID, details, result)
}

// RecordWithActor stores an audit log with explicit actor metadata (used for login/public flows).
func (a *AuditRecorder) RecordWithActor(r *http.Request, userID *int, username, rol, action, entity, entityID string, details map[string]interface{}, result string) {
	if a == nil || a.auditService == nil {
		return
	}

	ua := strings.TrimSpace(r.Header.Get("User-Agent"))
	if len(ua) > 300 {
		ua = ua[:300]
	}

	a.auditService.Record(r.Context(), &domain.AuditLog{
		UsuarioID: userID,
		Username:  username,
		Rol:       rol,
		Accion:    action,
		Entidad:   entity,
		EntidadID: entityID,
		Detalles:  details,
		IP:        middleware.ExtractClientIP(r, a.trustedProxies),
		UserAgent: ua,
		Resultado: result,
	})
}

// decodeJSONStrict decodes a single JSON object rejecting unknown fields and oversized payloads.
func decodeJSONStrict(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	if r.Body == nil {
		domain.WriteError(w, domain.APIErrBadRequest, "Cuerpo de solicitud vacío")
		return false
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			domain.WriteError(w, domain.APIErrPayloadTooLarge, "El cuerpo de la solicitud excede el límite permitido")
			return false
		}
		domain.WriteError(w, domain.APIErrBadRequest, "JSON inválido")
		return false
	}

	// Ensure no extra trailing tokens exist after the JSON object.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		domain.WriteError(w, domain.APIErrBadRequest, "JSON inválido: contenido adicional inesperado")
		return false
	}

	return true
}

func parsePathID(r *http.Request, param string) (int, bool) {
	raw := strings.TrimSpace(r.PathValue(param))
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parsePagination(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	return validator.ClampPagination(limit, page)
}

func writeServiceError(w http.ResponseWriter, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		domain.WriteError(w, domain.APIErrBadRequest, strings.TrimPrefix(err.Error(), domain.ErrValidation.Error()+": "))
	case errors.Is(err, domain.ErrNotFound):
		domain.WriteError(w, domain.APIErrNotFound, "Recurso no encontrado")
	case errors.Is(err, domain.ErrConflict):
		domain.WriteError(w, domain.APIErrConflict, strings.TrimPrefix(err.Error(), domain.ErrConflict.Error()+": "))
	case errors.Is(err, domain.ErrUnauthorized):
		domain.WriteError(w, domain.APIErrUnauthorized, "Usuario o contraseña incorrectos")
	case errors.Is(err, domain.ErrForbidden):
		msg := strings.TrimPrefix(err.Error(), domain.ErrForbidden.Error()+": ")
		if msg == "" || msg == domain.ErrForbidden.Error() {
			msg = "Acceso denegado"
		}
		domain.WriteError(w, domain.APIErrForbidden, msg)
	default:
		domain.WriteError(w, domain.APIErrServerError, fallbackMsg)
	}
}
