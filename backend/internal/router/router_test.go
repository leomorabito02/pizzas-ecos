package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pizzas-ecos/internal/controller"
	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

type noopProductSvc struct{}

func (noopProductSvc) ListProducts(ctx context.Context) ([]domain.Producto, error) { return nil, nil }
func (noopProductSvc) CreateProduct(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	return 1, nil
}
func (noopProductSvc) UpdateProduct(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	return nil
}
func (noopProductSvc) DeleteProduct(ctx context.Context, id int) error { return nil }

type noopVendorSvc struct{}

func (noopVendorSvc) ListVendors(ctx context.Context) ([]domain.Vendedor, error)      { return nil, nil }
func (noopVendorSvc) CreateVendor(ctx context.Context, nombre string) (int64, error)  { return 1, nil }
func (noopVendorSvc) UpdateVendor(ctx context.Context, id int, nombre string) error   { return nil }
func (noopVendorSvc) DeleteVendor(ctx context.Context, id int) error                  { return nil }

type noopUserSvc struct{}

func (noopUserSvc) ListUsers(ctx context.Context) ([]domain.User, error) { return []domain.User{}, nil }
func (noopUserSvc) CreateUser(ctx context.Context, u, p, r string) (int, error) {
	return 1, nil
}
func (noopUserSvc) UpdateUser(ctx context.Context, actorID, id int, u, p, r string, activo *bool) error {
	return nil
}
func (noopUserSvc) SetUserActive(ctx context.Context, actorID, id int, activo bool) error {
	return nil
}
func (noopUserSvc) DeleteUser(ctx context.Context, actorID, id int) error { return nil }

type noopAuditSvc struct{}

func (noopAuditSvc) Record(ctx context.Context, entry *domain.AuditLog) {}
func (noopAuditSvc) ListLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error) {
	return []domain.AuditLog{}, nil
}

type stubActiveChecker struct {
	activeByID map[int]bool
}

func (s stubActiveChecker) IsActive(ctx context.Context, userID int) (bool, error) {
	v, ok := s.activeByID[userID]
	if !ok {
		return true, nil
	}
	return v, nil
}

type noopSaleSvc struct{}

func (noopSaleSvc) CreateSale(ctx context.Context, req *domain.CreateSaleRequest) (int, error) {
	return 1, nil
}
func (noopSaleSvc) UpdateSale(ctx context.Context, id int, req *domain.UpdateSaleRequest) error {
	return nil
}
func (noopSaleSvc) GetStatistics(ctx context.Context, limit, offset int) (map[string]interface{}, error) {
	return map[string]interface{}{}, nil
}
func (noopSaleSvc) GetSaleByID(ctx context.Context, ventaID, vendedorID int) (*domain.VentaStats, error) {
	return &domain.VentaStats{ID: ventaID}, nil
}
func (noopSaleSvc) GetAllSales(ctx context.Context, limit, offset int, vendedor, cliente string) ([]domain.VentaStats, error) {
	return nil, nil
}
func (noopSaleSvc) GetDeliveries(ctx context.Context, query, estado, tipoEntrega string) (*domain.DeliveriesResponse, error) {
	return &domain.DeliveriesResponse{Ventas: []domain.VentaStats{}}, nil
}
func (noopSaleSvc) GetVendorDashboard(ctx context.Context, vendedorID, limit, offset int, cliente string) (*domain.VendorDashboardResponse, error) {
	return &domain.VendorDashboardResponse{Vendedor: domain.Vendedor{ID: vendedorID, Nombre: "Test"}}, nil
}

type noopAuthSvc struct{}

func (noopAuthSvc) Login(ctx context.Context, u, p string) (*domain.LoginResponse, error) {
	return nil, domain.ErrUnauthorized
}

type noopDataSvc struct{}

func (noopDataSvc) GetInitialData(ctx context.Context) (*domain.DataResponse, error) {
	return &domain.DataResponse{}, nil
}
func (noopDataSvc) GetEventConfig(ctx context.Context) (domain.EventConfig, error) {
	return domain.EventConfig{}, nil
}
func (noopDataSvc) UpdateEventConfig(ctx context.Context, req *domain.UpdateEventConfigRequest) (domain.EventConfig, error) {
	return domain.EventConfig{}, nil
}
func (noopDataSvc) ClearDatabase(ctx context.Context) error { return nil }

type noopDonationSvc struct{}

func (noopDonationSvc) CreateDonation(ctx context.Context, req *domain.CreateDonationRequest) (int, error) {
	return 1, nil
}
func (noopDonationSvc) ListDonations(ctx context.Context, limit, offset int) ([]domain.Donacion, error) {
	return []domain.Donacion{}, nil
}
func (noopDonationSvc) DeleteDonation(ctx context.Context, id int) error { return nil }

func TestRouter_AdminRoutesRequireAuthAndRole(t *testing.T) {
	// Arrange
	jwtMgr, _ := security.NewJWTManager([]byte("super-strong-test-secret-key-32bytes"), "pizzas-ecos", time.Hour)
	superTok, _ := jwtMgr.Generate(domain.User{ID: 1, Username: "boss", Rol: "superadmin"})
	adminTok, _ := jwtMgr.Generate(domain.User{ID: 2, Username: "ops", Rol: "admin"})
	disabledTok, _ := jwtMgr.Generate(domain.User{ID: 3, Username: "ex_admin", Rol: "superadmin"})

	h := New(Dependencies{
		SaleCtrl:          controller.NewSaleController(noopSaleSvc{}),
		ProductCtrl:       controller.NewProductController(noopProductSvc{}),
		VendorCtrl:        controller.NewVendorController(noopVendorSvc{}),
		UserCtrl:          controller.NewUserController(noopUserSvc{}),
		AuthCtrl:          controller.NewAuthController(noopAuthSvc{}),
		DataCtrl:          controller.NewDataController(noopDataSvc{}),
		DonationCtrl:      controller.NewDonationController(noopDonationSvc{}),
		AuditCtrl:         controller.NewAuditController(noopAuditSvc{}),
		JWTManager:        jwtMgr,
		ActiveUserChecker: stubActiveChecker{activeByID: map[int]bool{1: true, 2: true, 3: false}},
		AllowedOrigins:    []string{"https://ecos-ventas-pizzas.netlify.app"},
		MaxBodyBytes:      1 << 20,
	})

	protectedCases := []struct {
		method string
		path   string
	}{
		{http.MethodDelete, "/api/v1/productos/42"},
		{http.MethodPut, "/api/v1/productos/42"},
		{http.MethodPost, "/api/v1/productos"},
		{http.MethodDelete, "/api/v1/vendedores/5"},
		{http.MethodGet, "/api/v1/usuarios"},
		{http.MethodPut, "/api/v1/usuarios/3"},
		{http.MethodPut, "/api/v1/usuarios/3/estado"},
		{http.MethodDelete, "/api/v1/usuarios/3"},
		{http.MethodGet, "/api/v1/audit-logs"},
		{http.MethodPut, "/api/v1/config"},
		{http.MethodDelete, "/api/v1/donaciones/1"},
		{http.MethodPost, "/api/v1/limpiar-base-datos"},
	}

	for _, tc := range protectedCases {
		t.Run("unauthenticated "+tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s without token = %d, want 401", tc.method, tc.path, rec.Code)
			}
		})
	}

	// Legacy routes must no longer exist
	legacyCases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/submit"},
		{http.MethodPost, "/api/v1/login"},
		{http.MethodGet, "/api/v1/estadisticas-sheet"},
		{http.MethodDelete, "/api/v1/eliminar-producto/42"},
	}
	for _, tc := range legacyCases {
		t.Run("removed legacy "+tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("legacy %s %s = %d, want 404", tc.method, tc.path, rec.Code)
			}
		})
	}

	// Standard admin is forbidden from superadmin-only routes
	for _, path := range []string{"/api/v1/usuarios", "/api/v1/audit-logs"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+adminTok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("GET %s with standard admin token = %d, want 403", path, rec.Code)
		}
	}

	// Deactivated superadmin is immediately revoked (401)
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/usuarios", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+disabledTok)
	revokedRec := httptest.NewRecorder()
	h.ServeHTTP(revokedRec, revokedReq)
	if revokedRec.Code != http.StatusUnauthorized {
		t.Errorf("GET /api/v1/usuarios with deactivated user = %d, want 401", revokedRec.Code)
	}

	// Active superadmin can access /api/v1/usuarios and /api/v1/audit-logs
	for _, path := range []string{"/api/v1/usuarios", "/api/v1/audit-logs"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+superTok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s with superadmin token = %d, want 200", path, rec.Code)
		}
	}
}
