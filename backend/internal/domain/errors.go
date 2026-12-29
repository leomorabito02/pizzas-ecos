package domain

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Sentinel domain errors mapped cleanly to HTTP responses by controllers.
var (
	ErrValidation   = errors.New("validation error")
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("resource conflict")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

// ResponseError is the standard API error envelope.
type ResponseError struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
	Code    string `json:"code"`
	Details string `json:"details,omitempty"`
}

// ResponseSuccess is the standard API success envelope.
type ResponseSuccess struct {
	Status  int         `json:"status"`
	Data    interface{} `json:"data"`
	Message string      `json:"message,omitempty"`
}

// APIError defines a standardized HTTP error category.
type APIError struct {
	Code     string
	Message  string
	HTTPCode int
}

var (
	APIErrBadRequest = APIError{
		Code:     "BAD_REQUEST",
		Message:  "Solicitud inválida",
		HTTPCode: http.StatusBadRequest,
	}
	APIErrNotFound = APIError{
		Code:     "NOT_FOUND",
		Message:  "Recurso no encontrado",
		HTTPCode: http.StatusNotFound,
	}
	APIErrUnauthorized = APIError{
		Code:     "UNAUTHORIZED",
		Message:  "No autorizado",
		HTTPCode: http.StatusUnauthorized,
	}
	APIErrForbidden = APIError{
		Code:     "FORBIDDEN",
		Message:  "Acceso denegado",
		HTTPCode: http.StatusForbidden,
	}
	APIErrConflict = APIError{
		Code:     "CONFLICT",
		Message:  "Recurso en conflicto",
		HTTPCode: http.StatusConflict,
	}
	APIErrTooManyRequests = APIError{
		Code:     "RATE_LIMIT_EXCEEDED",
		Message:  "Demasiadas solicitudes",
		HTTPCode: http.StatusTooManyRequests,
	}
	APIErrPayloadTooLarge = APIError{
		Code:     "PAYLOAD_TOO_LARGE",
		Message:  "El cuerpo de la solicitud excede el tamaño máximo permitido",
		HTTPCode: http.StatusRequestEntityTooLarge,
	}
	APIErrServerError = APIError{
		Code:     "INTERNAL_SERVER_ERROR",
		Message:  "Error interno del servidor",
		HTTPCode: http.StatusInternalServerError,
	}
)

// WriteError writes a standardized JSON error response without leaking internal stack details.
func WriteError(w http.ResponseWriter, apiErr APIError, details string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.HTTPCode)

	msg := apiErr.Message
	if details != "" {
		msg = details
	}

	_ = json.NewEncoder(w).Encode(ResponseError{
		Status:  apiErr.HTTPCode,
		Message: msg,
		Error:   msg,
		Code:    apiErr.Code,
		Details: details,
	})
}

// WriteSuccess writes a standardized JSON success response.
func WriteSuccess(w http.ResponseWriter, statusCode int, data interface{}, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	_ = json.NewEncoder(w).Encode(ResponseSuccess{
		Status:  statusCode,
		Data:    data,
		Message: message,
	})
}
