package controller

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/validator"
)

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
		domain.WriteError(w, domain.APIErrForbidden, "Acceso denegado")
	default:
		domain.WriteError(w, domain.APIErrServerError, fallbackMsg)
	}
}
