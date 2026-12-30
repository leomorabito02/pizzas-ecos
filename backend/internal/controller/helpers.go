package controller

import (
	"context"
	"crypto/subtle"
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

// ConfigReader provides read access to event configuration and operational feature toggles.
type ConfigReader interface {
	GetEventConfig(ctx context.Context) (domain.EventConfig, error)
}

// isAdminBypass returns true when the request carries a valid, active admin/superadmin session
// (with double-submit CSRF verification when authenticated via cookie).
func isAdminBypass(r *http.Request, checker middleware.ActiveUserChecker) bool {
	claims, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		return false
	}
	role := strings.ToLower(strings.TrimSpace(claims.Rol))
	if role != "admin" && role != "superadmin" {
		return false
	}
	// When authenticated via cookie (no Authorization Bearer header), verify CSRF token to prevent CSRF bypass.
	if strings.TrimSpace(r.Header.Get("Authorization")) == "" {
		csrfCookie, err := r.Cookie(middleware.CSRFCookieName)
		csrfHeader := strings.TrimSpace(r.Header.Get(middleware.CSRFHeaderName))
		if err != nil || csrfCookie.Value == "" || csrfHeader == "" ||
			subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(csrfHeader)) != 1 {
			return false
		}
	}
	if checker != nil && claims.UserID > 0 {
		active, err := checker.IsActive(r.Context(), claims.UserID)
		if err != nil || !active {
			return false
		}
	}
	return true
}

// resolveClosureMessage returns the admin-configured closure message or a sensible default.
func resolveClosureMessage(configured, fallback string) string {
	if msg := strings.TrimSpace(configured); msg != "" {
		return msg
	}
	return fallback
}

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

	a.RecordWithActor(r, AuditActorEvent{
		UserID:   userID,
		Username: username,
		Rol:      rol,
		Action:   action,
		Entity:   entity,
		EntityID: entityID,
		Details:  details,
		Result:   result,
	})
}

// AuditActorEvent groups actor and event metadata for explicit audit logging.
type AuditActorEvent struct {
	UserID   *int
	Username string
	Rol      string
	Action   string
	Entity   string
	EntityID string
	Details  map[string]interface{}
	Result   string
}

// RecordWithActor stores an audit log with explicit actor metadata (used for login/public flows).
func (a *AuditRecorder) RecordWithActor(r *http.Request, ev AuditActorEvent) {
	if a == nil || a.auditService == nil {
		return
	}

	ua := strings.TrimSpace(r.Header.Get("User-Agent"))
	if len(ua) > 300 {
		ua = ua[:300]
	}

	a.auditService.Record(r.Context(), &domain.AuditLog{
		UsuarioID: ev.UserID,
		Username:  ev.Username,
		Rol:       ev.Rol,
		Accion:    ev.Action,
		Entidad:   ev.Entity,
		EntidadID: ev.EntityID,
		Detalles:  ev.Details,
		IP:        middleware.ExtractClientIP(r, a.trustedProxies),
		UserAgent: ua,
		Resultado: ev.Result,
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
