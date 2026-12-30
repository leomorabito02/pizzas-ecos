package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

type fakeTxManager struct {
	called bool
}

func (f *fakeTxManager) WithTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	f.called = true
	return fn(ctx)
}

type mockSaleRepo struct {
	capturedTotal  float64
	capturedItems  []domain.ProductItem
	insertErr      error
	belongsResult  bool
	vendorSummary  *domain.VendorSummary
	summary        map[string]interface{}
}

func (m *mockSaleRepo) InsertSale(ctx context.Context, clienteID *int, vendedorID int, total float64, paymentMethod, estado, tipoEntrega string) (int, error) {
	m.capturedTotal = total
	if m.insertErr != nil {
		return 0, m.insertErr
	}
	return 99, nil
}
func (m *mockSaleRepo) InsertSaleDetail(ctx context.Context, ventaID int, item domain.ProductItem) error {
	m.capturedItems = append(m.capturedItems, item)
	return nil
}
func (m *mockSaleRepo) UpdateSaleHeader(ctx context.Context, ventaID int, estado, paymentMethod, tipoEntrega string) error {
	return nil
}
func (m *mockSaleRepo) UpdateSaleCustomer(ctx context.Context, ventaID, clienteID int) error {
	return nil
}
func (m *mockSaleRepo) DeleteSaleDetails(ctx context.Context, ventaID int, detailIDs []int) error {
	return nil
}
func (m *mockSaleRepo) UpdateSaleDetail(ctx context.Context, ventaID, detailID, cantidad int, subtotal float64) error {
	return nil
}
func (m *mockSaleRepo) RecalculateSaleTotal(ctx context.Context, ventaID int) (float64, error) {
	return 0, nil
}
func (m *mockSaleRepo) BelongsToVendor(ctx context.Context, ventaID, vendedorID int) (bool, error) {
	return m.belongsResult, nil
}
func (m *mockSaleRepo) GetAllSales(ctx context.Context, includeCancelled bool, limit, offset, vendedorID int) ([]domain.VentaStats, error) {
	return nil, nil
}
func (m *mockSaleRepo) GetSummary(ctx context.Context) (map[string]interface{}, error) {
	if m.summary != nil {
		return m.summary, nil
	}
	return map[string]interface{}{}, nil
}
func (m *mockSaleRepo) GetVendorsWithStats(ctx context.Context) ([]map[string]interface{}, error) {
	return nil, nil
}
func (m *mockSaleRepo) GetVendorSummary(ctx context.Context, vendedorID int) (*domain.VendorSummary, error) {
	if m.vendorSummary != nil {
		return m.vendorSummary, nil
	}
	return &domain.VendorSummary{}, nil
}

type mockProductRepo struct {
	prices map[int]float64
}

func (m *mockProductRepo) ListActive(ctx context.Context) ([]domain.Producto, error) { return nil, nil }
func (m *mockProductRepo) GetActivePrice(ctx context.Context, productID int) (float64, error) {
	p, ok := m.prices[productID]
	if !ok {
		return 0, domain.ErrNotFound
	}
	return p, nil
}
func (m *mockProductRepo) Create(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	return 1, nil
}
func (m *mockProductRepo) Update(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	return nil
}
func (m *mockProductRepo) SoftDelete(ctx context.Context, id int) error { return nil }

type mockVendorRepo struct {
	id  int
	err error
}

func (m *mockVendorRepo) List(ctx context.Context) ([]domain.Vendedor, error) { return nil, nil }
func (m *mockVendorRepo) GetByID(ctx context.Context, id int) (*domain.Vendedor, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &domain.Vendedor{ID: id, Nombre: "Juan Pérez"}, nil
}
func (m *mockVendorRepo) GetIDByName(ctx context.Context, name string) (int, error) {
	return m.id, m.err
}
func (m *mockVendorRepo) Create(ctx context.Context, name string) (int64, error) { return 1, nil }
func (m *mockVendorRepo) Update(ctx context.Context, id int, name string) error  { return nil }
func (m *mockVendorRepo) Delete(ctx context.Context, id int) error               { return nil }

type mockCustomerRepo struct{}

func (m *mockCustomerRepo) GetByVendor(ctx context.Context) (map[string][]domain.Cliente, error) {
	return nil, nil
}
func (m *mockCustomerRepo) GetByVendorID(ctx context.Context, vendedorID int) ([]domain.Cliente, error) {
	return []domain.Cliente{{ID: 10, Nombre: "Ana"}}, nil
}
func (m *mockCustomerRepo) GetByName(ctx context.Context, name string) (int, int, bool, error) {
	return 10, 0, true, nil
}
func (m *mockCustomerRepo) Create(ctx context.Context, name string, phone *int) (int, error) {
	return 10, nil
}
func (m *mockCustomerRepo) UpdatePhone(ctx context.Context, id int, phone *int) error { return nil }

type mockUserRepo struct {
	user *domain.User
	hash string
	err  error
}

func (m *mockUserRepo) List(ctx context.Context) ([]domain.User, error) { return nil, nil }
func (m *mockUserRepo) GetByUsername(ctx context.Context, username string) (*domain.User, string, error) {
	return m.user, m.hash, m.err
}
func (m *mockUserRepo) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	return false, nil
}
func (m *mockUserRepo) Create(ctx context.Context, username, passwordHash, role string) (int, error) {
	return 1, nil
}
func (m *mockUserRepo) Update(ctx context.Context, id int, username, passwordHash, role string) error {
	return nil
}
func (m *mockUserRepo) Delete(ctx context.Context, id int) error { return nil }

type mockDonationRepo struct {
	summary domain.DonationSummary
}

func (m *mockDonationRepo) Create(ctx context.Context, req *domain.CreateDonationRequest) (int, error) {
	return 1, nil
}
func (m *mockDonationRepo) List(ctx context.Context, limit, offset int) ([]domain.Donacion, error) {
	return nil, nil
}
func (m *mockDonationRepo) GetSummary(ctx context.Context) (domain.DonationSummary, error) {
	return m.summary, nil
}
func (m *mockDonationRepo) Delete(ctx context.Context, id int) error { return nil }

func TestSaleService_CreateSale_UsesServerSidePrices(t *testing.T) {
	// Arrange: client tries to tamper price from 2500 to 1
	txMgr := &fakeTxManager{}
	saleRepo := &mockSaleRepo{}
	prodRepo := &mockProductRepo{prices: map[int]float64{1: 2500.0}}
	vendorRepo := &mockVendorRepo{id: 3}
	custRepo := &mockCustomerRepo{}
	svc := NewSaleService(txMgr, saleRepo, prodRepo, vendorRepo, custRepo, &mockDonationRepo{})

	req := &domain.CreateSaleRequest{
		Vendedor:      "Juan Pérez",
		Cliente:       "María García",
		PaymentMethod: "efectivo",
		Estado:        "pagada",
		TipoEntrega:   "retiro",
		Items: []domain.ProductItem{
			{ProductID: 1, Cantidad: 3, Precio: 1.0, Total: 3.0}, // tampered
		},
	}

	// Act
	saleID, err := svc.CreateSale(context.Background(), req)

	// Assert
	if err != nil {
		t.Fatalf("CreateSale() error = %v", err)
	}
	if !txMgr.called {
		t.Error("CreateSale() must execute inside TxManager")
	}
	if saleID != 99 {
		t.Errorf("saleID = %d, want 99", saleID)
	}
	if saleRepo.capturedTotal != 7500.0 {
		t.Errorf("capturedTotal = %.2f, want 7500.00 (server-side price)", saleRepo.capturedTotal)
	}
	if len(saleRepo.capturedItems) != 1 || saleRepo.capturedItems[0].Precio != 2500.0 {
		t.Errorf("unexpected captured items: %+v", saleRepo.capturedItems)
	}
}

func TestSaleService_CreateSale_RejectsUnknownProduct(t *testing.T) {
	// Arrange
	svc := NewSaleService(&fakeTxManager{}, &mockSaleRepo{}, &mockProductRepo{prices: map[int]float64{}}, &mockVendorRepo{id: 1}, &mockCustomerRepo{}, &mockDonationRepo{})
	req := &domain.CreateSaleRequest{
		Vendedor: "Juan", Cliente: "Ana",
		Items: []domain.ProductItem{{ProductID: 999, Cantidad: 1}},
	}

	// Act
	_, err := svc.CreateSale(context.Background(), req)

	// Assert
	if !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation, got %v", err)
	}
}

func TestAuthService_Login(t *testing.T) {
	// Arrange
	hash, _ := security.HashPassword("secret123")
	jwtMgr, _ := security.NewJWTManager([]byte("super-strong-test-secret-key-32bytes"), "pizzas-ecos", time.Hour)
	svc := NewAuthService(&mockUserRepo{
		user: &domain.User{ID: 1, Username: "admin", Rol: "admin"},
		hash: hash,
	}, jwtMgr)

	// Act: valid password
	resp, err := svc.Login(context.Background(), "admin", "secret123")

	// Assert
	if err != nil {
		t.Fatalf("Login() unexpected error: %v", err)
	}
	if resp.Token == "" || resp.User.Username != "admin" {
		t.Errorf("unexpected login response: %+v", resp)
	}

	// Act: invalid password
	if _, err := svc.Login(context.Background(), "admin", "wrongpass"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized for wrong password, got %v", err)
	}
}

func TestSaleService_UpdateSale_RejectsForeignVendorSale(t *testing.T) {
	// Arrange
	vID := 5
	saleRepo := &mockSaleRepo{belongsResult: false}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockDonationRepo{})
	req := &domain.UpdateSaleRequest{
		VendedorID:    &vID,
		Estado:        "pagada",
		PaymentMethod: "efectivo",
		TipoEntrega:   "retiro",
	}

	// Act
	err := svc.UpdateSale(context.Background(), 42, req)

	// Assert
	if !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden when vendor does not own sale, got %v", err)
	}
}

func TestSaleService_GetVendorDashboard(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{
		vendorSummary: &domain.VendorSummary{VentasTotales: 4, VentasPagadas: 3, VentasSinPagar: 1, Pagado: 9000, Deuda: 3000},
	}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{id: 2}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act
	dash, err := svc.GetVendorDashboard(context.Background(), 2, 10, 0)

	// Assert
	if err != nil {
		t.Fatalf("GetVendorDashboard() error = %v", err)
	}
	if dash.Vendedor.ID != 2 || dash.Resumen.VentasTotales != 4 || dash.Resumen.VentasSinPagar != 1 {
		t.Errorf("unexpected dashboard: %+v", dash)
	}
}

func TestSaleService_GetStatistics_IncludesDonations(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{
		summary: map[string]interface{}{
			"efectivo_cobrado":      10000.0,
			"transferencia_cobrada": 5000.0,
			"total_cobrado":         15000.0,
		},
	}
	donationRepo := &mockDonationRepo{
		summary: domain.DonationSummary{
			Count:         2,
			Efectivo:      1500.0,
			Transferencia: 2500.0,
			Total:         4000.0,
		},
	}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, donationRepo)

	// Act
	stats, err := svc.GetStatistics(context.Background(), 10, 0)

	// Assert
	if err != nil {
		t.Fatalf("GetStatistics() error = %v", err)
	}
	resumen := stats["resumen"].(map[string]interface{})
	if resumen["efectivo_cobrado"] != 10000.0 {
		t.Errorf("efectivo_cobrado = %v, want 10000 (sales only)", resumen["efectivo_cobrado"])
	}
	if resumen["transferencia_cobrada"] != 5000.0 {
		t.Errorf("transferencia_cobrada = %v, want 5000 (sales only)", resumen["transferencia_cobrada"])
	}
	if resumen["donaciones_efectivo"] != 1500.0 || resumen["donaciones_transferencia"] != 2500.0 {
		t.Errorf("unexpected donation breakdown: %+v", resumen)
	}
	if resumen["total_cobrado"] != 19000.0 {
		t.Errorf("total_cobrado = %v, want 19000 (sales + donations)", resumen["total_cobrado"])
	}
	if resumen["donaciones_total"] != 4000.0 || resumen["donaciones_cantidad"] != 2 {
		t.Errorf("unexpected donation summary fields: %+v", resumen)
	}
}
