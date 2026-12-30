package middleware

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/security"
)

const (
	AuthCookieName = "auth_token"
	CSRFCookieName = "csrf_token"
	CSRFHeaderName = "X-CSRF-Token"
)

// IsSecureRequest returns true when the request arrived over HTTPS or behind an HTTPS reverse proxy.
func IsSecureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// GenerateCSRFToken returns a cryptographically random 32-byte hex token.
func GenerateCSRFToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return generateRequestID()
	}
	return hex.EncodeToString(b)
}

type ctxKey string

const (
	requestIDKey ctxKey = "request_id"
	authUserKey  ctxKey = "auth_user"
)

// RequestIDFromContext returns the correlation ID attached to the request context.
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// AuthUserFromContext returns authenticated JWT claims attached by AuthMiddleware.
func AuthUserFromContext(ctx context.Context) (*domain.TokenClaims, bool) {
	claims, ok := ctx.Value(authUserKey).(*domain.TokenClaims)
	return claims, ok && claims != nil
}

// RecoveryMiddleware catches panics across the entire handler chain and returns a safe 500 JSON error.
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("Unhandled panic recovered", "PANIC", map[string]interface{}{
					"request_id": RequestIDFromContext(r.Context()),
					"path":       r.URL.Path,
					"method":     r.Method,
				})
				domain.WriteError(w, domain.APIErrServerError, "Error interno del servidor")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// RequestIDMiddleware ensures every HTTP request carries a unique correlation ID.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if id == "" || len(id) > 64 {
			id = generateRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func generateRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405")))
	}
	return hex.EncodeToString(b)
}

// SecurityHeadersMiddleware adds defensive HTTP headers on every response.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware enforces a strict Origin allowlist and handles OPTIONS preflight before auth/rate-limiting.
func CORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	allowedSet := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimRight(strings.TrimSpace(o), "/")
		if trimmed != "" && trimmed != "*" {
			allowedSet[trimmed] = true
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
			w.Header().Add("Vary", "Origin")
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")

			if origin != "" {
				if allowedSet[origin] {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token, X-Idempotency-Key, X-Requested-With, X-Request-ID")
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Max-Age", "86400")
				} else if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			}

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// BodyLimitMiddleware caps incoming request bodies to prevent memory exhaustion DoS.
func BodyLimitMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LoggingMiddleware records structured HTTP access logs using trusted client IP extraction.
func LoggingMiddleware(trustedProxies []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			wrapped := &statusResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			next.ServeHTTP(wrapped, r)

			logger.LogHTTPRequest(
				RequestIDFromContext(r.Context()),
				r.Method,
				r.URL.Path,
				ExtractClientIP(r, trustedProxies),
				wrapped.statusCode,
				time.Since(start),
				r.Header.Get("User-Agent"),
			)
		})
	}
}

func extractAuthToken(r *http.Request) (tokenStr string, usedCookie bool, errMsg string) {
	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			return "", false, "Formato de token inválido"
		}
		return strings.TrimSpace(parts[1]), false, ""
	}
	if c, err := r.Cookie(AuthCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value), true, ""
	}
	return "", false, "Token requerido para esta acción"
}

func validateDoubleSubmitCSRF(r *http.Request) bool {
	csrfCookie, err := r.Cookie(CSRFCookieName)
	csrfHeader := strings.TrimSpace(r.Header.Get(CSRFHeaderName))
	if err != nil || csrfCookie.Value == "" || csrfHeader == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(csrfHeader)) == 1
}

// AuthMiddleware verifies JWT from Authorization Bearer header or HttpOnly auth_token cookie.
// When authenticated via cookie on state-changing methods, it enforces Double-Submit Cookie CSRF validation.
func AuthMiddleware(jwtManager *security.JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			tokenStr, usedCookie, errMsg := extractAuthToken(r)
			if errMsg != "" {
				domain.WriteError(w, domain.APIErrUnauthorized, errMsg)
				return
			}

			claims, err := jwtManager.Parse(tokenStr)
			if err != nil {
				domain.WriteError(w, domain.APIErrUnauthorized, "Token inválido o expirado")
				return
			}

			if usedCookie && isStateChangingMethod(r.Method) && !validateDoubleSubmitCSRF(r) {
				domain.WriteError(w, domain.APIErrForbidden, "Token CSRF inválido o faltante")
				return
			}

			ctx := context.WithValue(r.Context(), authUserKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isStateChangingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func extractOptionalToken(r *http.Request) string {
	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return strings.TrimSpace(parts[1])
		}
		return ""
	}
	if c, err := r.Cookie(AuthCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// OptionalAuthMiddleware parses a valid JWT from Bearer header or HttpOnly cookie if present,
// attaching claims to context without rejecting unauthenticated requests.
func OptionalAuthMiddleware(jwtManager *security.JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tokenStr := extractOptionalToken(r); tokenStr != "" {
				if claims, err := jwtManager.Parse(tokenStr); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), authUserKey, claims))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ActiveUserChecker verifies that an authenticated user still exists and is active.
type ActiveUserChecker interface {
	IsActive(ctx context.Context, userID int) (bool, error)
}

func ensureActiveUser(w http.ResponseWriter, r *http.Request, checker ActiveUserChecker, userID int) bool {
	if userID <= 0 {
		return true
	}
	active, err := checker.IsActive(r.Context(), userID)
	if err != nil {
		logger.Error("ActiveUserMiddleware check failed", "AUTH_STATUS_ERROR", map[string]interface{}{"user_id": userID, "error": err.Error()})
		domain.WriteError(w, domain.APIErrServerError, "Error verificando sesión")
		return false
	}
	if !active {
		domain.WriteError(w, domain.APIErrUnauthorized, "Sesión revocada o cuenta desactivada")
		return false
	}
	return true
}

// ActiveUserMiddleware immediately rejects requests whose JWT belongs to a deactivated or deleted user.
func ActiveUserMiddleware(checker ActiveUserChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if checker == nil {
				next.ServeHTTP(w, r)
				return
			}
			claims, ok := AuthUserFromContext(r.Context())
			if !ok {
				domain.WriteError(w, domain.APIErrUnauthorized, "Autenticación requerida")
				return
			}
			if !ensureActiveUser(w, r, checker, claims.UserID) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRole enforces role-based access control after AuthMiddleware.
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[strings.ToLower(strings.TrimSpace(role))] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := AuthUserFromContext(r.Context())
			if !ok {
				domain.WriteError(w, domain.APIErrUnauthorized, "Autenticación requerida")
				return
			}
			if !allowed[strings.ToLower(strings.TrimSpace(claims.Rol))] {
				domain.WriteError(w, domain.APIErrForbidden, "Permisos insuficientes para esta acción")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiter implements a bounded-memory per-IP fixed-window rate limiter with temporary banning.
type RateLimiter struct {
	mu            sync.Mutex
	entries       map[string]*ipWindow
	limit         int
	window        time.Duration
	blockDuration time.Duration
	maxEntries    int
	stopCh        chan struct{}
	stopOnce      sync.Once
}

type ipWindow struct {
	count        int
	windowStart  time.Time
	blockedUntil time.Time
	lastSeen     time.Time
}

// NewRateLimiter creates a rate limiter enforcing up to limit requests per window per IP.
func NewRateLimiter(limit int, window, blockDuration time.Duration, maxEntries int) *RateLimiter {
	if maxEntries <= 0 {
		maxEntries = 10000
	}
	rl := &RateLimiter{
		entries:       make(map[string]*ipWindow),
		limit:         limit,
		window:        window,
		blockDuration: blockDuration,
		maxEntries:    maxEntries,
		stopCh:        make(chan struct{}),
	}
	go rl.cleanupLoop()
	return rl
}

// Close stops the background cleanup goroutine.
func (rl *RateLimiter) Close() {
	rl.stopOnce.Do(func() {
		close(rl.stopCh)
	})
}

// Allow checks whether the client IP is permitted to execute another request.
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	entry, exists := rl.entries[ip]
	if !exists {
		if len(rl.entries) >= rl.maxEntries {
			rl.evictStaleLocked(now)
			if len(rl.entries) >= rl.maxEntries {
				// Reject rather than growing memory unboundedly under distributed spoofing.
				return false
			}
		}
		rl.entries[ip] = &ipWindow{
			count:       1,
			windowStart: now,
			lastSeen:    now,
		}
		return true
	}

	entry.lastSeen = now
	if !entry.blockedUntil.IsZero() && now.Before(entry.blockedUntil) {
		return false
	}

	if now.Sub(entry.windowStart) >= rl.window {
		entry.count = 1
		entry.windowStart = now
		entry.blockedUntil = time.Time{}
		return true
	}

	entry.count++
	if entry.count > rl.limit {
		if rl.blockDuration > 0 {
			entry.blockedUntil = now.Add(rl.blockDuration)
		}
		return false
	}
	return true
}

func (rl *RateLimiter) evictStaleLocked(now time.Time) {
	cutoff := rl.window * 2
	if rl.blockDuration > cutoff {
		cutoff = rl.blockDuration
	}
	for ip, e := range rl.entries {
		if now.Sub(e.lastSeen) > cutoff && now.After(e.blockedUntil) {
			delete(rl.entries, ip)
		}
	}
}

func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			rl.mu.Lock()
			rl.evictStaleLocked(time.Now())
			rl.mu.Unlock()
		case <-rl.stopCh:
			return
		}
	}
}

// Middleware wraps an http.Handler with per-IP rate limiting using trusted proxy resolution.
func (rl *RateLimiter) Middleware(trustedProxies []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			ip := ExtractClientIP(r, trustedProxies)
			if !rl.Allow(ip) {
				w.Header().Set("Retry-After", "60")
				domain.WriteError(w, domain.APIErrTooManyRequests, "Demasiadas solicitudes, intente nuevamente más tarde")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ExtractClientIP resolves the client IP safely, only honoring X-Forwarded-For when RemoteAddr is a trusted proxy.
func ExtractClientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	remoteIP := parseRemoteIP(r.RemoteAddr)
	if !remoteIP.IsValid() {
		return r.RemoteAddr
	}

	if !isTrustedProxy(remoteIP, trustedProxies) {
		return remoteIP.String()
	}

	xff := r.Header.Get("X-Forwarded-For")
	if xff != "" {
		// Walk from rightmost hop backwards to find the first untrusted IP.
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			if addr, err := netip.ParseAddr(candidate); err == nil {
				if !isTrustedProxy(addr, trustedProxies) {
					return addr.String()
				}
			}
		}
	}

	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, err := netip.ParseAddr(xri); err == nil {
			return addr.String()
		}
	}

	return remoteIP.String()
}

func parseRemoteIP(remoteAddr string) netip.Addr {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return netip.Addr{}
	}
	return addr
}

func isTrustedProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

type statusResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}
