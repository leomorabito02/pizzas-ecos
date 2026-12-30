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
	SaleCtrl       *controller.SaleController
	ProductCtrl    *controller.ProductController
	VendorCtrl     *controller.VendorController
	UserCtrl       *controller.UserController
	AuthCtrl       *controller.AuthController
	DataCtrl       *controller.DataController
	DonationCtrl   *controller.DonationController
	JWTManager     *security.JWTManager
	GlobalLimiter  *middleware.RateLimiter
	LoginLimiter   *middleware.RateLimiter
	AllowedOrigins []string
	TrustedProxies []netip.Prefix
	MaxBodyBytes   int64
}

// New builds the Go 1.25 http.ServeMux with explicit per-route RBAC and correctly ordered global middleware.
// Middleware order (outermost -> innermost):
// Recovery -> RequestID -> SecurityHeaders -> CORS -> Logging -> GlobalRateLimit -> BodyLimit -> Mux (Route + Per-Route Auth/RBAC)
func New(deps Dependencies) http.Handler {
	mux := http.NewServeMux()

	authMW := middleware.AuthMiddleware(deps.JWTManager)
	adminRoleMW := middleware.RequireRole("admin")
	adminOnly := func(h http.HandlerFunc) http.Handler {
		return authMW(adminRoleMW(h))
	}

	loginHandler := http.Handler(http.HandlerFunc(deps.AuthCtrl.Login))
	if deps.LoginLimiter != nil {
		loginHandler = deps.LoginLimiter.Middleware(deps.TrustedProxies)(loginHandler)
	}

	// Health
	mux.HandleFunc("GET /api/v1/health", deps.DataCtrl.Health)

	// Authentication (stricter brute-force rate limit on login)
	mux.Handle("POST /api/v1/auth/login", loginHandler)
	mux.Handle("GET /api/v1/auth/me", middleware.OptionalAuthMiddleware(deps.JWTManager)(http.HandlerFunc(deps.AuthCtrl.Me)))
	mux.HandleFunc("POST /api/v1/auth/logout", deps.AuthCtrl.Logout)

	// Public operational endpoints
	mux.HandleFunc("GET /api/v1/data", deps.DataCtrl.GetInitialData)
	mux.HandleFunc("GET /api/v1/config", deps.DataCtrl.GetConfig)
	mux.HandleFunc("GET /api/v1/productos", deps.ProductCtrl.List)
	mux.HandleFunc("GET /api/v1/vendedores", deps.VendorCtrl.List)

	// Sales
	mux.HandleFunc("POST /api/v1/ventas", deps.SaleCtrl.Create)
	mux.HandleFunc("PUT /api/v1/ventas/{id}", deps.SaleCtrl.Update)
	mux.HandleFunc("GET /api/v1/ventas/estadisticas", deps.SaleCtrl.GetStatistics)
	mux.HandleFunc("GET /api/v1/ventas/todas", deps.SaleCtrl.ListAll)
	mux.HandleFunc("GET /api/v1/ventas/vendedor", deps.SaleCtrl.GetByVendor)

	// Donations (public create/list, admin-only delete)
	if deps.DonationCtrl != nil {
		mux.HandleFunc("POST /api/v1/donaciones", deps.DonationCtrl.Create)
		mux.HandleFunc("GET /api/v1/donaciones", deps.DonationCtrl.List)
		mux.Handle("DELETE /api/v1/donaciones/{id}", adminOnly(deps.DonationCtrl.Delete))
	}

	// Admin-only Products
	mux.Handle("POST /api/v1/productos", adminOnly(deps.ProductCtrl.Create))
	mux.Handle("PUT /api/v1/productos/{id}", adminOnly(deps.ProductCtrl.Update))
	mux.Handle("DELETE /api/v1/productos/{id}", adminOnly(deps.ProductCtrl.Delete))

	// Admin-only Vendors
	mux.Handle("POST /api/v1/vendedores", adminOnly(deps.VendorCtrl.Create))
	mux.Handle("PUT /api/v1/vendedores/{id}", adminOnly(deps.VendorCtrl.Update))
	mux.Handle("DELETE /api/v1/vendedores/{id}", adminOnly(deps.VendorCtrl.Delete))

	// Admin-only Users
	mux.Handle("GET /api/v1/usuarios", adminOnly(deps.UserCtrl.List))
	mux.Handle("POST /api/v1/usuarios", adminOnly(deps.UserCtrl.Create))
	mux.Handle("PUT /api/v1/usuarios/{id}", adminOnly(deps.UserCtrl.Update))
	mux.Handle("DELETE /api/v1/usuarios/{id}", adminOnly(deps.UserCtrl.Delete))

	// Admin-only event configuration & destructive reset
	mux.Handle("PUT /api/v1/config", adminOnly(deps.DataCtrl.UpdateConfig))
	mux.Handle("POST /api/v1/limpiar-base-datos", adminOnly(deps.DataCtrl.ClearDatabase))

	// Compose global middleware chain from innermost to outermost.
	var handler http.Handler = mux
	if deps.MaxBodyBytes > 0 {
		handler = middleware.BodyLimitMiddleware(deps.MaxBodyBytes)(handler)
	}
	if deps.GlobalLimiter != nil {
		handler = deps.GlobalLimiter.Middleware(deps.TrustedProxies)(handler)
	}
	handler = middleware.LoggingMiddleware(deps.TrustedProxies)(handler)
	handler = middleware.CORSMiddleware(deps.AllowedOrigins)(handler)
	handler = middleware.SecurityHeadersMiddleware(handler)
	handler = middleware.RequestIDMiddleware(handler)
	handler = middleware.RecoveryMiddleware(handler)

	return handler
}
