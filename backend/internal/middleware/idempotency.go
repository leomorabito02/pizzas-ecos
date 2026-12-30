package middleware

import (
	"bytes"
	"context"
	"net/http"
	"strings"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
)

const IdempotencyHeaderName = "X-Idempotency-Key"

// IdempotencyStore abstracts persistent storage for idempotent POST responses.
type IdempotencyStore interface {
	Get(ctx context.Context, key, endpoint string) (statusCode int, body []byte, found bool, err error)
	Save(ctx context.Context, key, endpoint string, statusCode int, body []byte) error
}

type captureResponseWriter struct {
	http.ResponseWriter
	statusCode int
	buf        bytes.Buffer
}

func (w *captureResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureResponseWriter) Write(p []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	w.buf.Write(p)
	return w.ResponseWriter.Write(p)
}

func isValidIdempotencyChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == ':'
}

func isValidIdempotencyKey(key string) bool {
	if len(key) < 8 || len(key) > 128 {
		return false
	}
	for _, r := range key {
		if !isValidIdempotencyChar(r) {
			return false
		}
	}
	return true
}

func tryReplayIdempotent(w http.ResponseWriter, r *http.Request, store IdempotencyStore, key, endpoint string) bool {
	status, body, found, err := store.Get(r.Context(), key, endpoint)
	if err != nil {
		logger.Warn("Idempotency lookup failed", map[string]interface{}{"endpoint": endpoint, "error": err.Error()})
		return false
	}
	if !found {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Idempotent-Replayed", "true")
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return true
}

func saveIdempotentResponse(ctx context.Context, store IdempotencyStore, key, endpoint string, rec *captureResponseWriter) {
	if rec.statusCode < 200 || rec.statusCode >= 300 || rec.buf.Len() == 0 {
		return
	}
	if err := store.Save(ctx, key, endpoint, rec.statusCode, rec.buf.Bytes()); err != nil {
		logger.Warn("Idempotency save failed", map[string]interface{}{"endpoint": endpoint, "error": err.Error()})
	}
}

// IdempotencyMiddleware replays cached 2xx responses for duplicate X-Idempotency-Key requests,
// preventing double creation of sales or donations on flaky mobile connections.
func IdempotencyMiddleware(store IdempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				next.ServeHTTP(w, r)
				return
			}

			key := strings.TrimSpace(r.Header.Get(IdempotencyHeaderName))
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !isValidIdempotencyKey(key) {
				domain.WriteError(w, domain.APIErrBadRequest, "X-Idempotency-Key inválido")
				return
			}

			endpoint := r.Method + " " + r.URL.Path
			if tryReplayIdempotent(w, r, store, key, endpoint) {
				return
			}

			rec := &captureResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			next.ServeHTTP(rec, r)
			saveIdempotentResponse(r.Context(), store, key, endpoint, rec)
		})
	}
}
