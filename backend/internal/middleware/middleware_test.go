package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

func TestCORSMiddleware_StrictAllowlist(t *testing.T) {
	// Arrange
	mw := CORSMiddleware([]string{"https://ecos-ventas-pizzas.netlify.app"})
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Act: allowed origin preflight
	reqAllowed := httptest.NewRequest(http.MethodOptions, "/api/v1/productos", nil)
	reqAllowed.Header.Set("Origin", "https://ecos-ventas-pizzas.netlify.app")
	recAllowed := httptest.NewRecorder()
	handler.ServeHTTP(recAllowed, reqAllowed)

	// Act: untrusted origin preflight
	reqEvil := httptest.NewRequest(http.MethodOptions, "/api/v1/productos", nil)
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	recEvil := httptest.NewRecorder()
	handler.ServeHTTP(recEvil, reqEvil)

	// Assert
	if recAllowed.Code != http.StatusNoContent {
		t.Errorf("allowed OPTIONS status = %d, want 204", recAllowed.Code)
	}
	if recAllowed.Header().Get("Access-Control-Allow-Origin") != "https://ecos-ventas-pizzas.netlify.app" {
		t.Errorf("missing Access-Control-Allow-Origin for allowed origin")
	}
	if recEvil.Code != http.StatusForbidden {
		t.Errorf("untrusted OPTIONS status = %d, want 403", recEvil.Code)
	}
	if recEvil.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("untrusted origin must never be reflected in ACAO header")
	}
}

func TestAuthAndRequireRole(t *testing.T) {
	// Arrange
	jwtMgr, _ := security.NewJWTManager([]byte("super-strong-test-secret-key-32bytes"), "pizzas-ecos", time.Hour)
	adminTok, _ := jwtMgr.Generate(domain.User{ID: 1, Username: "boss", Rol: "admin"})
	vendorTok, _ := jwtMgr.Generate(domain.User{ID: 2, Username: "seller", Rol: "vendedor"})

	protected := AuthMiddleware(jwtMgr)(RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
	}{
		{"missing token", "", http.StatusUnauthorized},
		{"malformed header", "Token abc", http.StatusUnauthorized},
		{"non-admin role rejected", "Bearer " + vendorTok, http.StatusForbidden},
		{"admin role accepted", "Bearer " + adminTok, http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodDelete, "/api/v1/productos/10", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()

			// Act
			protected.ServeHTTP(rec, req)

			// Assert
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
		})
	}
}

func TestAuthMiddleware_CookieAndCSRF(t *testing.T) {
	// Arrange
	jwtMgr, _ := security.NewJWTManager([]byte("super-strong-test-secret-key-32bytes"), "pizzas-ecos", time.Hour)
	adminTok, _ := jwtMgr.Generate(domain.User{ID: 1, Username: "boss", Rol: "admin"})
	protected := AuthMiddleware(jwtMgr)(RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// GET with HttpOnly cookie succeeds without CSRF header
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/usuarios", nil)
	getReq.AddCookie(&http.Cookie{Name: AuthCookieName, Value: adminTok})
	getRec := httptest.NewRecorder()
	protected.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Errorf("GET with cookie status = %d, want 200", getRec.Code)
	}

	// DELETE with cookie but missing CSRF header fails with 403
	delNoCSRF := httptest.NewRequest(http.MethodDelete, "/api/v1/productos/5", nil)
	delNoCSRF.AddCookie(&http.Cookie{Name: AuthCookieName, Value: adminTok})
	delNoCSRFRec := httptest.NewRecorder()
	protected.ServeHTTP(delNoCSRFRec, delNoCSRF)
	if delNoCSRFRec.Code != http.StatusForbidden {
		t.Errorf("DELETE with cookie and no CSRF status = %d, want 403", delNoCSRFRec.Code)
	}

	// DELETE with matching CSRF cookie + header succeeds
	delValid := httptest.NewRequest(http.MethodDelete, "/api/v1/productos/5", nil)
	delValid.AddCookie(&http.Cookie{Name: AuthCookieName, Value: adminTok})
	delValid.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: "csrf-secret-123"})
	delValid.Header.Set(CSRFHeaderName, "csrf-secret-123")
	delValidRec := httptest.NewRecorder()
	protected.ServeHTTP(delValidRec, delValid)
	if delValidRec.Code != http.StatusOK {
		t.Errorf("DELETE with valid cookie+CSRF status = %d, want 200", delValidRec.Code)
	}
}

func TestExtractClientIP_IgnoresSpoofedXFFWhenUntrusted(t *testing.T) {
	// Arrange
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}

	// Untrusted direct client tries to spoof X-Forwarded-For
	reqSpoof := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSpoof.RemoteAddr = "203.0.113.55:12345"
	reqSpoof.Header.Set("X-Forwarded-For", "1.2.3.4")

	// Trusted proxy forwards real client IP
	reqProxied := httptest.NewRequest(http.MethodGet, "/", nil)
	reqProxied.RemoteAddr = "10.0.0.5:443"
	reqProxied.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.2")

	// Act
	ipSpoof := ExtractClientIP(reqSpoof, trusted)
	ipProxied := ExtractClientIP(reqProxied, trusted)

	// Assert
	if ipSpoof != "203.0.113.55" {
		t.Errorf("spoofed IP = %q, want 203.0.113.55", ipSpoof)
	}
	if ipProxied != "198.51.100.7" {
		t.Errorf("proxied IP = %q, want 198.51.100.7", ipProxied)
	}
}

func TestRecoveryAndBodyLimit(t *testing.T) {
	// Arrange
	panicHandler := RecoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()

	// Act
	panicHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	// Assert
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("RecoveryMiddleware status = %d, want 500", rec.Code)
	}

	// Body limit check
	limited := BodyLimitMiddleware(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 64)
		_, err := r.Body.Read(buf)
		if err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	recBody := httptest.NewRecorder()
	limited.ServeHTTP(recBody, httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString("0123456789012345")))
	if recBody.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("BodyLimitMiddleware status = %d, want 413", recBody.Code)
	}
}

type memoryIdempotencyStore struct {
	data map[string]struct {
		status int
		body   []byte
	}
}

func (m *memoryIdempotencyStore) Get(ctx context.Context, key, endpoint string) (int, []byte, bool, error) {
	v, ok := m.data[key+"|"+endpoint]
	return v.status, v.body, ok, nil
}
func (m *memoryIdempotencyStore) Save(ctx context.Context, key, endpoint string, statusCode int, body []byte) error {
	m.data[key+"|"+endpoint] = struct {
		status int
		body   []byte
	}{status: statusCode, body: append([]byte(nil), body...)}
	return nil
}

func TestIdempotencyMiddleware_ReplaysDuplicateRequests(t *testing.T) {
	// Arrange
	store := &memoryIdempotencyStore{data: make(map[string]struct {
		status int
		body   []byte
	})}
	calls := 0
	h := IdempotencyMiddleware(store)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":99}}`))
	}))

	// Act: first request
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/ventas", nil)
	req1.Header.Set(IdempotencyHeaderName, "uuid-1234-5678-90ab")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)

	// Act: duplicate retry with same key
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/ventas", nil)
	req2.Header.Set(IdempotencyHeaderName, "uuid-1234-5678-90ab")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)

	// Act: invalid short key
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/ventas", nil)
	reqBad.Header.Set(IdempotencyHeaderName, "bad")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)

	// Assert
	if calls != 1 {
		t.Errorf("handler calls = %d, want 1", calls)
	}
	if rec1.Code != http.StatusCreated || rec2.Code != http.StatusCreated {
		t.Errorf("codes = (%d, %d), want (201, 201)", rec1.Code, rec2.Code)
	}
	if rec2.Header().Get("X-Idempotent-Replayed") != "true" {
		t.Error("expected X-Idempotent-Replayed: true on duplicate request")
	}
	if rec2.Body.String() != `{"data":{"id":99}}` {
		t.Errorf("replayed body = %q", rec2.Body.String())
	}
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("invalid key status = %d, want 400", recBad.Code)
	}
}

func TestGzipMiddleware_CompressesWhenAccepted(t *testing.T) {
	// Arrange
	h := GzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"world","payload":"compressed_json_response"}`))
	}))

	// Act: with Accept-Encoding: gzip
	req := httptest.NewRequest(http.MethodGet, "/api/v1/data", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// Assert
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", rec.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader error: %v", err)
	}
	defer func() { _ = gr.Close() }()
	decoded, err := io.ReadAll(gr)
	if err != nil || string(decoded) != `{"hello":"world","payload":"compressed_json_response"}` {
		t.Errorf("decoded body = %q, err = %v", string(decoded), err)
	}
}
