package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"pizzas-ecos/internal/domain"
)

type mockAuditRepo struct {
	recorded []*domain.AuditLog
	err      error
}

func (m *mockAuditRepo) Record(ctx context.Context, entry *domain.AuditLog) error {
	if m.err != nil {
		return m.err
	}
	m.recorded = append(m.recorded, entry)
	return nil
}

func (m *mockAuditRepo) List(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error) {
	if m.err != nil {
		return nil, m.err
	}
	return []domain.AuditLog{{ID: 1, Accion: "LOGIN_SUCCESS"}}, nil
}

type mockAdminRepo struct {
	cleared bool
	err     error
}

func (m *mockAdminRepo) ClearOperationalData(ctx context.Context) error {
	m.cleared = true
	return m.err
}

func TestUserService_CRUDAndGuards(t *testing.T) {
	// Arrange
	repo := &mockUserRepo{
		user:             &domain.User{ID: 10, Username: "boss", Rol: "superadmin", Activo: true},
		activeSuperCount: 1,
	}
	svc := NewUserService(repo)

	// Act & Assert: ListUsers
	if _, err := svc.ListUsers(context.Background()); err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}

	// Act & Assert: CreateUser
	if id, err := svc.CreateUser(context.Background(), "newadmin", "Password123!", "admin"); err != nil || id != 1 {
		t.Fatalf("CreateUser() = (%d, %v), want (1, nil)", id, err)
	}

	// Act & Assert: UpdateUser self-deactivate rejected
	falseVal := false
	if err := svc.UpdateUser(context.Background(), 10, 10, "boss", "", "superadmin", &falseVal); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation on self-deactivate, got %v", err)
	}

	// Act & Assert: UpdateUser demoting last superadmin rejected
	if err := svc.UpdateUser(context.Background(), 1, 10, "boss", "", "admin", nil); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation when demoting last superadmin, got %v", err)
	}

	// Act & Assert: UpdateUser succeeds with password when >=2 superadmins
	repo.activeSuperCount = 2
	if err := svc.UpdateUser(context.Background(), 1, 10, "boss", "NewPass123!", "admin", &falseVal); err != nil {
		t.Errorf("UpdateUser() unexpected error: %v", err)
	}

	// Act & Assert: SetUserActive self-deactivate rejected
	if err := svc.SetUserActive(context.Background(), 10, 10, false); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation on SetUserActive self, got %v", err)
	}

	// Act & Assert: SetUserActive last superadmin rejected
	repo.activeSuperCount = 1
	if err := svc.SetUserActive(context.Background(), 1, 10, false); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation on SetUserActive last superadmin, got %v", err)
	}

	// Act & Assert: SetUserActive enables user
	if err := svc.SetUserActive(context.Background(), 1, 10, true); err != nil {
		t.Errorf("SetUserActive(true) unexpected error: %v", err)
	}
}

func TestProductAndVendorServices_CacheLifecycle(t *testing.T) {
	// Arrange
	cache := NewCatalogCache(30 * time.Second)
	prodSvc := NewCachedProductService(&fakeTxManager{}, &mockProductRepo{prices: map[int]float64{1: 1000}}, cache)
	vendSvc := NewCachedVendorService(&mockVendorRepo{id: 1}, cache)

	// Act & Assert: Product mutations
	if err := prodSvc.UpdateProduct(context.Background(), 1, &domain.UpdateProductRequest{TipoPizza: "Muzza", Precio: 1200}); err != nil {
		t.Fatalf("UpdateProduct() error = %v", err)
	}
	if err := prodSvc.DeleteProduct(context.Background(), 1); err != nil {
		t.Fatalf("DeleteProduct() error = %v", err)
	}
	if plainProd := NewProductService(&fakeTxManager{}, &mockProductRepo{}); plainProd == nil {
		t.Fatal("expected non-nil ProductService")
	}

	// Act & Assert: Vendor cache & mutations
	if _, err := vendSvc.ListVendors(context.Background()); err != nil {
		t.Fatalf("ListVendors() error = %v", err)
	}
	if _, err := vendSvc.CreateVendor(context.Background(), "Laura"); err != nil {
		t.Fatalf("CreateVendor() error = %v", err)
	}
	if err := vendSvc.UpdateVendor(context.Background(), 1, "Laura M"); err != nil {
		t.Fatalf("UpdateVendor() error = %v", err)
	}
	if err := vendSvc.DeleteVendor(context.Background(), 1); err != nil {
		t.Fatalf("DeleteVendor() error = %v", err)
	}
	if plainVend := NewVendorService(&mockVendorRepo{}); plainVend == nil {
		t.Fatal("expected non-nil VendorService")
	}
}

func TestDonationAndAuditServices(t *testing.T) {
	// Arrange
	donSvc := NewDonationService(&mockDonationRepo{})
	auditRepo := &mockAuditRepo{}
	auditSvc := NewAuditService(auditRepo)

	// Act & Assert: Donation CRUD
	if id, err := donSvc.CreateDonation(context.Background(), &domain.CreateDonationRequest{Monto: 500, PaymentMethod: "efectivo"}); err != nil || id != 1 {
		t.Fatalf("CreateDonation() = (%d, %v)", id, err)
	}
	if _, err := donSvc.ListDonations(context.Background(), 10, 0); err != nil {
		t.Fatalf("ListDonations() error = %v", err)
	}
	if err := donSvc.DeleteDonation(context.Background(), 1); err != nil {
		t.Fatalf("DeleteDonation() error = %v", err)
	}

	// Act & Assert: Audit Record (nil + ok + error) and ListLogs
	auditSvc.Record(context.Background(), nil)
	auditSvc.Record(context.Background(), &domain.AuditLog{Accion: "LOGIN_SUCCESS"})
	if len(auditRepo.recorded) != 1 {
		t.Errorf("recorded len = %d, want 1", len(auditRepo.recorded))
	}
	logs, err := auditSvc.ListLogs(context.Background(), domain.AuditLogFilter{Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("ListLogs() = (%v, %v)", logs, err)
	}
	auditRepo.err = errors.New("db down")
	auditSvc.Record(context.Background(), &domain.AuditLog{Accion: "FAIL"})
}

func TestDataService_GetInitialDataAndClearDatabase(t *testing.T) {
	// Arrange
	adminRepo := &mockAdminRepo{}
	cfgRepo := &mockConfigRepo{cfg: domain.EventConfig{VentasHabilitadas: true}}
	cache := NewCatalogCache(30 * time.Second)
	svc := NewCachedDataService(&fakeTxManager{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockProductRepo{}, adminRepo, cfgRepo, cache)

	// Act
	initial, err := svc.GetInitialData(context.Background())

	// Assert
	if err != nil || initial == nil {
		t.Fatalf("GetInitialData() = (%v, %v)", initial, err)
	}
	if _, err := svc.GetEventConfig(context.Background()); err != nil {
		t.Fatalf("GetEventConfig() error = %v", err)
	}
	if err := svc.ClearDatabase(context.Background()); err != nil || !adminRepo.cleared {
		t.Fatalf("ClearDatabase() err=%v cleared=%v", err, adminRepo.cleared)
	}
}

func TestSaleService_UpdateSale_HappyPath(t *testing.T) {
	// Arrange
	detID := 10
	vID := 3
	cliente := "Sofía"
	phone := domain.FlexibleInt(1199998888)
	saleRepo := &mockSaleRepo{belongsResult: true}
	prodRepo := &mockProductRepo{prices: map[int]float64{1: 3000, 2: 4000}}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, prodRepo, &mockVendorRepo{id: 3}, &mockCustomerRepo{}, &mockDonationRepo{})

	req := &domain.UpdateSaleRequest{
		VendedorID:        &vID,
		Estado:            "pagada",
		PaymentMethod:     "transferencia",
		TipoEntrega:       "delivery",
		Cliente:           &cliente,
		TelefonoCliente:   &phone,
		ProductosEliminar: []int{5},
		Productos: []domain.UpdateSaleItem{
			{DetalleID: nil, ProductoID: 1, Cantidad: 2},
			{DetalleID: &detID, ProductoID: 2, Cantidad: 1},
		},
	}

	// Act
	err := svc.UpdateSale(context.Background(), 42, req)

	// Assert
	if err != nil {
		t.Fatalf("UpdateSale() unexpected error: %v", err)
	}
}
