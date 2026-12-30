package controller

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"pizzas-ecos/internal/domain"
)

type stubAuthService struct {
	resp *domain.LoginResponse
	err  error
}

func (s stubAuthService) Login(ctx context.Context, username, password string) (*domain.LoginResponse, error) {
	return s.resp, s.err
}

type stubAuditService struct {
	recorded int
	logs     []domain.AuditLog
	err      error
}

func (s *stubAuditService) Record(ctx context.Context, entry *domain.AuditLog) {
	s.recorded++
}
func (s *stubAuditService) ListLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error) {
	return s.logs, s.err
}

type stubProductService struct {
	err error
}

func (s stubProductService) ListProducts(ctx context.Context) ([]domain.Producto, error) {
	return []domain.Producto{{ID: 1, TipoPizza: "Muzza"}}, s.err
}
func (s stubProductService) CreateProduct(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	return 10, s.err
}
func (s stubProductService) UpdateProduct(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	return s.err
}
func (s stubProductService) DeleteProduct(ctx context.Context, id int) error {
	return s.err
}

type stubVendorService struct {
	err error
}

func (s stubVendorService) ListVendors(ctx context.Context) ([]domain.Vendedor, error) {
	return []domain.Vendedor{{ID: 1, Nombre: "Ana"}}, s.err
}
func (s stubVendorService) CreateVendor(ctx context.Context, nombre string) (int64, error) {
	return 5, s.err
}
func (s stubVendorService) UpdateVendor(ctx context.Context, id int, nombre string) error {
	return s.err
}
func (s stubVendorService) DeleteVendor(ctx context.Context, id int) error {
	return s.err
}

type stubUserService struct {
	err error
}

func (s stubUserService) ListUsers(ctx context.Context) ([]domain.User, error) {
	return []domain.User{{ID: 1, Username: "admin", Rol: "superadmin", Activo: true}}, s.err
}
func (s stubUserService) CreateUser(ctx context.Context, username, password, role string) (int, error) {
	return 2, s.err
}
func (s stubUserService) UpdateUser(ctx context.Context, actorID, id int, username, password, role string, activo *bool) error {
	return s.err
}
func (s stubUserService) SetUserActive(ctx context.Context, actorID, id int, activo bool) error {
	return s.err
}
func (s stubUserService) DeleteUser(ctx context.Context, actorID, id int) error {
	return s.err
}

func TestAuthController_LoginMeLogout(t *testing.T) {
	// Arrange
	auditSvc := &stubAuditService{}
	audit := NewAuditRecorder(auditSvc, nil)
	ctrl := NewAuthController(stubAuthService{
		resp: &domain.LoginResponse{
			Token: "tok123",
			User:  domain.User{ID: 1, Username: "admin", Rol: "superadmin", Activo: true},
		},
	}).WithAudit(audit).WithActiveChecker(stubActiveChecker{active: true})

	// Act: valid login
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"admin","password":"secret"}`))
	loginRec := httptest.NewRecorder()
	ctrl.Login(loginRec, loginReq)

	// Assert
	if loginRec.Code != http.StatusOK || len(loginRec.Result().Cookies()) < 2 {
		t.Fatalf("login code=%d cookies=%d body=%s", loginRec.Code, len(loginRec.Result().Cookies()), loginRec.Body.String())
	}

	// Act: failed login
	badCtrl := NewAuthController(stubAuthService{err: domain.ErrUnauthorized}).WithAudit(audit)
	badRec := httptest.NewRecorder()
	badCtrl.Login(badRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"admin","password":"wrong"}`)))
	if badRec.Code != http.StatusUnauthorized {
		t.Errorf("failed login code=%d, want 401", badRec.Code)
	}

	// Act: Me (unauthenticated returns 200) and Logout
	meRec := httptest.NewRecorder()
	ctrl.Me(meRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if meRec.Code != http.StatusOK {
		t.Errorf("Me code=%d, want 200", meRec.Code)
	}
	logoutRec := httptest.NewRecorder()
	ctrl.Logout(logoutRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil))
	if logoutRec.Code != http.StatusOK {
		t.Errorf("Logout code=%d, want 200", logoutRec.Code)
	}
	if auditSvc.recorded < 2 {
		t.Errorf("expected >=2 audit records, got %d", auditSvc.recorded)
	}
}

func TestProductController_CRUD(t *testing.T) {
	// Arrange
	ctrl := NewProductController(stubProductService{}).WithAudit(NewAuditRecorder(&stubAuditService{}, nil))

	// List
	recList := httptest.NewRecorder()
	ctrl.List(recList, httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil))
	if recList.Code != http.StatusOK {
		t.Errorf("List code=%d, want 200", recList.Code)
	}

	// Create valid
	recCreate := httptest.NewRecorder()
	ctrl.Create(recCreate, httptest.NewRequest(http.MethodPost, "/api/v1/productos", bytes.NewBufferString(`{"tipo_pizza":"Napo","precio":5000}`)))
	if recCreate.Code != http.StatusCreated {
		t.Errorf("Create code=%d, want 201 body=%s", recCreate.Code, recCreate.Body.String())
	}

	// Create invalid
	recBad := httptest.NewRecorder()
	ctrl.Create(recBad, httptest.NewRequest(http.MethodPost, "/api/v1/productos", bytes.NewBufferString(`{"tipo_pizza":"","precio":0}`)))
	if recBad.Code != http.StatusBadRequest {
		t.Errorf("Create invalid code=%d, want 400", recBad.Code)
	}

	// Update / Delete without path ID -> 400
	recUpd := httptest.NewRecorder()
	ctrl.Update(recUpd, httptest.NewRequest(http.MethodPut, "/api/v1/productos/abc", bytes.NewBufferString(`{"tipo_pizza":"Napo","precio":5000}`)))
	if recUpd.Code != http.StatusBadRequest {
		t.Errorf("Update invalid ID code=%d, want 400", recUpd.Code)
	}
	recDel := httptest.NewRecorder()
	ctrl.Delete(recDel, httptest.NewRequest(http.MethodDelete, "/api/v1/productos/abc", nil))
	if recDel.Code != http.StatusBadRequest {
		t.Errorf("Delete invalid ID code=%d, want 400", recDel.Code)
	}

	// List error -> 500
	errCtrl := NewProductController(stubProductService{err: errors.New("boom")})
	recErr := httptest.NewRecorder()
	errCtrl.List(recErr, httptest.NewRequest(http.MethodGet, "/api/v1/productos", nil))
	if recErr.Code != http.StatusInternalServerError {
		t.Errorf("List error code=%d, want 500", recErr.Code)
	}
}

func TestVendorAndDonationAndAuditControllers(t *testing.T) {
	// Arrange
	audit := NewAuditRecorder(&stubAuditService{logs: []domain.AuditLog{{ID: 1}}}, nil)
	vCtrl := NewVendorController(stubVendorService{}).WithAudit(audit)
	dCtrl := NewDonationController(stubDonationService{}).WithAudit(audit)
	aCtrl := NewAuditController(&stubAuditService{logs: []domain.AuditLog{{ID: 1, Accion: "LOGIN_SUCCESS"}}})

	// Vendor List & Create
	recVL := httptest.NewRecorder()
	vCtrl.List(recVL, httptest.NewRequest(http.MethodGet, "/api/v1/vendedores", nil))
	if recVL.Code != http.StatusOK {
		t.Errorf("Vendor List code=%d, want 200", recVL.Code)
	}
	recVC := httptest.NewRecorder()
	vCtrl.Create(recVC, httptest.NewRequest(http.MethodPost, "/api/v1/vendedores", bytes.NewBufferString(`{"nombre":"Carlos López"}`)))
	if recVC.Code != http.StatusCreated {
		t.Errorf("Vendor Create code=%d, want 201", recVC.Code)
	}

	// Donation List & Create
	recDL := httptest.NewRecorder()
	dCtrl.List(recDL, httptest.NewRequest(http.MethodGet, "/api/v1/donaciones", nil))
	if recDL.Code != http.StatusOK {
		t.Errorf("Donation List code=%d, want 200", recDL.Code)
	}
	recDC := httptest.NewRecorder()
	dCtrl.Create(recDC, httptest.NewRequest(http.MethodPost, "/api/v1/donaciones", bytes.NewBufferString(`{"monto":2000,"payment_method":"efectivo"}`)))
	if recDC.Code != http.StatusCreated {
		t.Errorf("Donation Create code=%d, want 201", recDC.Code)
	}

	// Audit List
	recAL := httptest.NewRecorder()
	aCtrl.List(recAL, httptest.NewRequest(http.MethodGet, "/api/v1/audit-logs?usuario_id=1&accion=login_success&limit=10&page=1", nil))
	if recAL.Code != http.StatusOK {
		t.Errorf("Audit List code=%d, want 200", recAL.Code)
	}
}

func TestUserController_ListAndCreate(t *testing.T) {
	// Arrange
	ctrl := NewUserController(stubUserService{}).WithAudit(NewAuditRecorder(&stubAuditService{}, nil))

	// List
	recL := httptest.NewRecorder()
	ctrl.List(recL, httptest.NewRequest(http.MethodGet, "/api/v1/usuarios", nil))
	if recL.Code != http.StatusOK {
		t.Errorf("User List code=%d, want 200", recL.Code)
	}

	// Create valid
	recC := httptest.NewRecorder()
	ctrl.Create(recC, httptest.NewRequest(http.MethodPost, "/api/v1/usuarios", bytes.NewBufferString(`{"username":"newadmin","password":"Password123!","rol":"admin"}`)))
	if recC.Code != http.StatusCreated {
		t.Errorf("User Create code=%d, want 201 body=%s", recC.Code, recC.Body.String())
	}

	// Invalid ID paths -> 400
	recU := httptest.NewRecorder()
	ctrl.Update(recU, httptest.NewRequest(http.MethodPut, "/api/v1/usuarios/bad", nil))
	if recU.Code != http.StatusBadRequest {
		t.Errorf("User Update bad ID code=%d, want 400", recU.Code)
	}
	recS := httptest.NewRecorder()
	ctrl.SetStatus(recS, httptest.NewRequest(http.MethodPut, "/api/v1/usuarios/bad/estado", nil))
	if recS.Code != http.StatusBadRequest {
		t.Errorf("User SetStatus bad ID code=%d, want 400", recS.Code)
	}
	recD := httptest.NewRecorder()
	ctrl.Delete(recD, httptest.NewRequest(http.MethodDelete, "/api/v1/usuarios/bad", nil))
	if recD.Code != http.StatusBadRequest {
		t.Errorf("User Delete bad ID code=%d, want 400", recD.Code)
	}
}

func TestSaleController_ListDeliveriesAndStats(t *testing.T) {
	// Arrange
	ctrl := NewSaleController(&stubSaleService{})

	// Act & Assert
	for _, tc := range []struct {
		name string
		fn   http.HandlerFunc
		url  string
	}{
		{"ListAll", ctrl.ListAll, "/api/v1/ventas?limit=10&page=1"},
		{"GetStatistics", ctrl.GetStatistics, "/api/v1/estadisticas?limit=10&page=1"},
		{"ListDeliveries", ctrl.ListDeliveries, "/api/v1/entregas?q=ana&estado=pendientes"},
	} {
		rec := httptest.NewRecorder()
		tc.fn(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s code=%d, want 200", tc.name, rec.Code)
		}
	}
}
