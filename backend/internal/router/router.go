package router

import (
	"net/http"
	"net/netip"

	"pizzas-ecos/internal/controller"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/security"
)

// Dependencies bundles controllers and middleware dependencies needed to mount the HTTP router.
type Dependencies struct {
	SaleCtrl          *controller.SaleController
	ProductCtrl       *controller.ProductController
	VendorCtrl        *controller.VendorController
	UserCtrl          *controller.UserController
	AuthCtrl          *controller.AuthController
	DataCtrl          *controller.DataController
	DonationCtrl      *controller.DonationController
	AuditCtrl         *controller.AuditController
	JWTManager        *security.JWTManager
	ActiveUserChecker middleware.ActiveUserChecker
	IdempotencyStore  middleware.IdempotencyStore
	GlobalLimiter     *middleware.RateLimiter
	LoginLimiter      *middleware.RateLimiter
	AllowedOrigins    []string
	TrustedProxies    []netip.Prefix
	MaxBodyBytes      int64
}

// New builds the Go 1.25 http.ServeMux with explicit per-route RBAC and correctly ordered global middleware.
// Middleware order (outermost -> innermost):
// Recovery -> RequestID -> SecurityHeaders -> CORS -> Logging -> GlobalRateLimit -> BodyLimit -> Mux (Route + Per-Route Auth/RBAC)
func New(deps Dependencies) http.Handler {
	mux := http.NewServeMux()

	authMW := middleware.AuthMiddleware(deps.JWTManager)
	optionalAuthMW := middleware.OptionalAuthMiddleware(deps.JWTManager)
	idempotencyMW := middleware.IdempotencyMiddleware(deps.IdempotencyStore)
	activeUserMW := middleware.ActiveUserMiddleware(deps.ActiveUserChecker)
	adminRoleMW := middleware.RequireRole("admin", "superadmin")
	superAdminRoleMW := middleware.RequireRole("superadmin")

	adminOnly := func(h http.HandlerFunc) http.Handler {
		return authMW(activeUserMW(adminRoleMW(h)))
	}
	superAdminOnly := func(h http.HandlerFunc) http.Handler {
		return authMW(activeUserMW(superAdminRoleMW(h)))
	}

	loginHandler := http.Handler(http.HandlerFunc(deps.AuthCtrl.Login))
	if deps.LoginLimiter != nil {
		loginHandler = deps.LoginLimiter.Middleware(deps.TrustedProxies)(loginHandler)
	}

	// Health (liveness + DB readiness probe)
	mux.HandleFunc("GET /api/v1/health", deps.DataCtrl.Health)
	mux.HandleFunc("GET /api/v1/health/ready", deps.DataCtrl.HealthReady)

	// Authentication (stricter brute-force rate limit on login)
	mux.Handle("POST /api/v1/auth/login", loginHandler)
	mux.Handle("GET /api/v1/auth/me", optionalAuthMW(http.HandlerFunc(deps.AuthCtrl.Me)))
	mux.Handle("POST /api/v1/auth/logout", optionalAuthMW(http.HandlerFunc(deps.AuthCtrl.Logout)))

	// Public operational endpoints
	mux.HandleFunc("GET /api/v1/data", deps.DataCtrl.GetInitialData)
	mux.HandleFunc("GET /api/v1/config", deps.DataCtrl.GetConfig)
	mux.HandleFunc("GET /api/v1/productos", deps.ProductCtrl.List)
	mux.HandleFunc("GET /api/v1/vendedores", deps.VendorCtrl.List)

	// Sales (optional auth attaches admin identity for audit logs; idempotency prevents duplicate creates)
	mux.Handle("POST /api/v1/ventas", idempotencyMW(optionalAuthMW(http.HandlerFunc(deps.SaleCtrl.Create))))
	mux.Handle("PUT /api/v1/ventas/{id}", optionalAuthMW(http.HandlerFunc(deps.SaleCtrl.Update)))
	mux.HandleFunc("GET /api/v1/ventas/estadisticas", deps.SaleCtrl.GetStatistics)
	mux.HandleFunc("GET /api/v1/ventas/todas", deps.SaleCtrl.ListAll)
	mux.HandleFunc("GET /api/v1/ventas/entregas", deps.SaleCtrl.ListDeliveries)
	mux.HandleFunc("GET /api/v1/ventas/vendedor", deps.SaleCtrl.GetByVendor)
	mux.HandleFunc("GET /api/v1/ventas/{id}", deps.SaleCtrl.GetByID)

	// Donations (public create/list with optional auth audit + idempotency; admin-only delete)
	if deps.DonationCtrl != nil {
		mux.Handle("POST /api/v1/donaciones", idempotencyMW(optionalAuthMW(http.HandlerFunc(deps.DonationCtrl.Create))))
		mux.HandleFunc("GET /api/v1/donaciones", deps.DonationCtrl.List)
		mux.Handle("DELETE /api/v1/donaciones/{id}", adminOnly(deps.DonationCtrl.Delete))
	}

	// Admin & Superadmin: Products
	mux.Handle("POST /api/v1/productos", adminOnly(deps.ProductCtrl.Create))
	mux.Handle("PUT /api/v1/productos/{id}", adminOnly(deps.ProductCtrl.Update))
	mux.Handle("DELETE /api/v1/productos/{id}", adminOnly(deps.ProductCtrl.Delete))

	// Admin & Superadmin: Vendors
	mux.Handle("POST /api/v1/vendedores", adminOnly(deps.VendorCtrl.Create))
	mux.Handle("PUT /api/v1/vendedores/{id}", adminOnly(deps.VendorCtrl.Update))
	mux.Handle("DELETE /api/v1/vendedores/{id}", adminOnly(deps.VendorCtrl.Delete))

	// Admin & Superadmin: Event configuration
	mux.Handle("PUT /api/v1/config", adminOnly(deps.DataCtrl.UpdateConfig))

	// Superadmin-only: Users management, Audit logs & destructive database reset
	mux.Handle("GET /api/v1/usuarios", superAdminOnly(deps.UserCtrl.List))
	mux.Handle("POST /api/v1/usuarios", superAdminOnly(deps.UserCtrl.Create))
	mux.Handle("PUT /api/v1/usuarios/{id}", superAdminOnly(deps.UserCtrl.Update))
	mux.Handle("PUT /api/v1/usuarios/{id}/estado", superAdminOnly(deps.UserCtrl.SetStatus))
	mux.Handle("DELETE /api/v1/usuarios/{id}", superAdminOnly(deps.UserCtrl.Delete))

	if deps.AuditCtrl != nil {
		mux.Handle("GET /api/v1/audit-logs", superAdminOnly(deps.AuditCtrl.List))
	}

	mux.Handle("POST /api/v1/limpiar-base-datos", superAdminOnly(deps.DataCtrl.ClearDatabase))

	// Compose global middleware chain from innermost to outermost.
	var handler http.Handler = mux
	if deps.MaxBodyBytes > 0 {
		handler = middleware.BodyLimitMiddleware(deps.MaxBodyBytes)(handler)
	}
	if deps.GlobalLimiter != nil {
		handler = deps.GlobalLimiter.Middleware(deps.TrustedProxies)(handler)
	}
	handler = middleware.GzipMiddleware(handler)
	handler = middleware.LoggingMiddleware(deps.TrustedProxies)(handler)
	handler = middleware.CORSMiddleware(deps.AllowedOrigins)(handler)
	handler = middleware.SecurityHeadersMiddleware(handler)
	handler = middleware.RequestIDMiddleware(handler)
	handler = middleware.RecoveryMiddleware(handler)

	return handler
}
