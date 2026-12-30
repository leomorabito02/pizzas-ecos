package service

import (
	"context"
	"errors"
	"fmt"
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
	capturedTotal   float64
	capturedItems   []domain.ProductItem
	insertErr       error
	updateHeaderErr error
	belongsResult   bool
	vendorSummary   *domain.VendorSummary
	summary         map[string]interface{}
	allSales        []domain.VentaStats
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
func (m *mockSaleRepo) UpdateSaleHeader(ctx context.Context, ventaID int, estado, paymentMethod, tipoEntrega string, expectedVersion *int) error {
	return m.updateHeaderErr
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
func (m *mockSaleRepo) GetVendorIDBySaleID(ctx context.Context, ventaID int) (int, error) {
	return 1, nil
}
func (m *mockSaleRepo) GetSaleByID(ctx context.Context, ventaID int) (*domain.VentaStats, error) {
	return &domain.VentaStats{ID: ventaID, Cliente: "Lucía", Estado: "sin_pagar"}, nil
}
func (m *mockSaleRepo) GetAllSales(ctx context.Context, includeCancelled bool, limit, offset, vendedorID int) ([]domain.VentaStats, error) {
	return m.allSales, nil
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

type mockCustomerRepo struct {
	records map[string]int
	nextID  int
}

func (m *mockCustomerRepo) key(vendedorID int, name string, phone int) string {
	return fmt.Sprintf("%d|%s|%d", vendedorID, name, phone)
}

func (m *mockCustomerRepo) GetByVendor(ctx context.Context) (map[string][]domain.Cliente, error) {
	return nil, nil
}
func (m *mockCustomerRepo) GetByVendorID(ctx context.Context, vendedorID int) ([]domain.Cliente, error) {
	return []domain.Cliente{{ID: 10, Nombre: "Ana"}}, nil
}
func (m *mockCustomerRepo) GetByVendorNameAndPhone(ctx context.Context, vendedorID int, name string, phone int) (int, bool, error) {
	if m.records == nil {
		return 10, true, nil
	}
	id, ok := m.records[m.key(vendedorID, name, phone)]
	return id, ok, nil
}
func (m *mockCustomerRepo) Create(ctx context.Context, vendedorID int, name string, phone *int) (int, error) {
	if m.records == nil {
		return 10, nil
	}
	p := 0
	if phone != nil {
		p = *phone
	}
	m.nextID++
	m.records[m.key(vendedorID, name, p)] = m.nextID
	return m.nextID, nil
}

type mockUserRepo struct {
	user             *domain.User
	hash             string
	err              error
	activeSuperCount int
	deletedID        int
	lastLoginUpdated bool
}

func (m *mockUserRepo) List(ctx context.Context) ([]domain.User, error) { return nil, nil }
func (m *mockUserRepo) GetByID(ctx context.Context, id int) (*domain.User, error) {
	if m.user != nil {
		return m.user, nil
	}
	return nil, domain.ErrNotFound
}
func (m *mockUserRepo) GetByUsername(ctx context.Context, username string) (*domain.User, string, error) {
	return m.user, m.hash, m.err
}
func (m *mockUserRepo) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	return false, nil
}
func (m *mockUserRepo) IsActive(ctx context.Context, id int) (bool, error) {
	if m.user != nil {
		return m.user.Activo, nil
	}
	return false, nil
}
func (m *mockUserRepo) CountActiveByRole(ctx context.Context, role string) (int, error) {
	return m.activeSuperCount, nil
}
func (m *mockUserRepo) UpdateLastLogin(ctx context.Context, id int) error {
	m.lastLoginUpdated = true
	return nil
}
func (m *mockUserRepo) Create(ctx context.Context, username, passwordHash, role string) (int, error) {
	return 1, nil
}
func (m *mockUserRepo) Update(ctx context.Context, id int, username, passwordHash, role string, activo *bool) error {
	return nil
}
func (m *mockUserRepo) SetActive(ctx context.Context, id int, activo bool) error { return nil }
func (m *mockUserRepo) Delete(ctx context.Context, id int) error {
	m.deletedID = id
	return nil
}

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
	repo := &mockUserRepo{
		user: &domain.User{ID: 1, Username: "admin", Rol: "superadmin", Activo: true},
		hash: hash,
	}
	svc := NewAuthService(repo, jwtMgr)

	// Act: valid password
	resp, err := svc.Login(context.Background(), "admin", "secret123")

	// Assert
	if err != nil {
		t.Fatalf("Login() unexpected error: %v", err)
	}
	if resp.Token == "" || resp.User.Username != "admin" {
		t.Errorf("unexpected login response: %+v", resp)
	}
	if !repo.lastLoginUpdated {
		t.Error("expected UpdateLastLogin to be called on successful login")
	}

	// Act: invalid password
	if _, err := svc.Login(context.Background(), "admin", "wrongpass"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized for wrong password, got %v", err)
	}

	// Act: inactive user must be blocked
	repo.user.Activo = false
	if _, err := svc.Login(context.Background(), "admin", "secret123"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden for inactive user, got %v", err)
	}
}

func TestUserService_SuperadminControls(t *testing.T) {
	// Arrange
	repo := &mockUserRepo{
		user:             &domain.User{ID: 2, Username: "boss2", Rol: "superadmin", Activo: true},
		activeSuperCount: 1,
	}
	svc := NewUserService(repo)

	// Act & Assert: cannot delete self
	if err := svc.DeleteUser(context.Background(), 2, 2); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation when deleting self, got %v", err)
	}

	// Act & Assert: cannot delete the last active superadmin
	if err := svc.DeleteUser(context.Background(), 1, 2); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("expected ErrValidation when deleting last active superadmin, got %v", err)
	}

	// Act & Assert: superadmins CAN delete each other when another active superadmin remains
	repo.activeSuperCount = 2
	if err := svc.DeleteUser(context.Background(), 1, 2); err != nil {
		t.Fatalf("expected superadmin deletion to succeed when >=2 active superadmins, got %v", err)
	}
	if repo.deletedID != 2 {
		t.Errorf("deletedID = %d, want 2", repo.deletedID)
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

func TestSaleService_GetSaleByID_EnforcesVendorOwnership(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{belongsResult: false}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act & Assert: foreign vendor gets ErrForbidden
	if _, err := svc.GetSaleByID(context.Background(), 27, 5); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden for foreign vendor, got %v", err)
	}

	// Act & Assert: owning vendor gets sale
	saleRepo.belongsResult = true
	venta, err := svc.GetSaleByID(context.Background(), 27, 5)
	if err != nil || venta == nil || venta.ID != 27 {
		t.Errorf("expected sale #27, got venta=%+v err=%v", venta, err)
	}
}

func TestSaleService_GetDeliveries_FiltersByVendorCustomerAndStatus(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{
		allSales: []domain.VentaStats{
			{ID: 1, Vendedor: "Leonardo", Cliente: "Lucía Pérez", Estado: "sin_pagar", TipoEntrega: "retiro"},
			{ID: 2, Vendedor: "María", Cliente: "Carlos Gómez", Estado: "pagada", TipoEntrega: "delivery"},
			{ID: 3, Vendedor: "Leonardo", Cliente: "Ana López", Estado: "entregada", TipoEntrega: "retiro"},
		},
	}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act: accent-insensitive search by customer + pending filter
	resp, err := svc.GetDeliveries(context.Background(), "lucia", "pendientes", "retiro")

	// Assert
	if err != nil {
		t.Fatalf("GetDeliveries() error = %v", err)
	}
	if resp.Resumen.Total != 3 || resp.Resumen.PendientesEntrega != 2 || resp.Resumen.Entregadas != 1 {
		t.Errorf("unexpected summary: %+v", resp.Resumen)
	}
	if len(resp.Ventas) != 1 || resp.Ventas[0].ID != 1 {
		t.Errorf("expected only sale #1, got %+v", resp.Ventas)
	}

	// Act: search by vendor returns all matching vendor sales when estado=""
	byVendor, err := svc.GetDeliveries(context.Background(), "leonardo", "", "")
	if err != nil || len(byVendor.Ventas) != 2 {
		t.Errorf("expected 2 sales for vendor leonardo, got %d (err=%v)", len(byVendor.Ventas), err)
	}
}

func TestSaleService_CustomerIsolation_ByVendorAndPhone(t *testing.T) {
	// Arrange: isolated in-memory customer store keyed by (vendedor_id, name, phone)
	custRepo := &mockCustomerRepo{records: map[string]int{}}
	prodRepo := &mockProductRepo{prices: map[int]float64{1: 1000}}
	saleRepo := &mockSaleRepo{}

	// Vendor 1 creates María (phone 111)
	svcV1 := NewSaleService(&fakeTxManager{}, saleRepo, prodRepo, &mockVendorRepo{id: 1}, custRepo, &mockDonationRepo{})
	// Vendor 2 creates María (phone 111) -> must NOT collide with Vendor 1
	svcV2 := NewSaleService(&fakeTxManager{}, saleRepo, prodRepo, &mockVendorRepo{id: 2}, custRepo, &mockDonationRepo{})

	// Act
	_, err1 := svcV1.CreateSale(context.Background(), &domain.CreateSaleRequest{
		Vendedor: "V1", Cliente: "María", TelefonoCliente: 3511111111,
		Items: []domain.ProductItem{{ProductID: 1, Cantidad: 1}},
	})
	_, err2 := svcV1.CreateSale(context.Background(), &domain.CreateSaleRequest{
		Vendedor: "V1", Cliente: "María", TelefonoCliente: 3512222222,
		Items: []domain.ProductItem{{ProductID: 1, Cantidad: 1}},
	})
	_, err3 := svcV2.CreateSale(context.Background(), &domain.CreateSaleRequest{
		Vendedor: "V2", Cliente: "María", TelefonoCliente: 3511111111,
		Items: []domain.ProductItem{{ProductID: 1, Cantidad: 1}},
	})
	// Repeat exact same (V1, María, 3511111111) -> must be idempotent (no 4th record)
	_, err4 := svcV1.CreateSale(context.Background(), &domain.CreateSaleRequest{
		Vendedor: "V1", Cliente: "María", TelefonoCliente: 3511111111,
		Items: []domain.ProductItem{{ProductID: 1, Cantidad: 1}},
	})

	// Assert
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		t.Fatalf("unexpected errors: %v %v %v %v", err1, err2, err3, err4)
	}
	if len(custRepo.records) != 3 {
		t.Errorf("expected 3 isolated customer records (V1+111, V1+222, V2+111), got %d: %+v", len(custRepo.records), custRepo.records)
	}
}

func TestSaleService_UpdateSale_PropagatesOptimisticLockConflict(t *testing.T) {
	// Arrange
	staleVersion := 1
	saleRepo := &mockSaleRepo{updateHeaderErr: domain.ErrConflict}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act
	err := svc.UpdateSale(context.Background(), 27, &domain.UpdateSaleRequest{
		Version:       &staleVersion,
		Estado:        "pagada",
		PaymentMethod: "efectivo",
		TipoEntrega:   "retiro",
	})

	// Assert
	if !errors.Is(err, domain.ErrConflict) {
		t.Errorf("expected ErrConflict on stale version, got %v", err)
	}
}

type countingProductRepo struct {
	mockProductRepo
	listCalls int
}

func (c *countingProductRepo) ListActive(ctx context.Context) ([]domain.Producto, error) {
	c.listCalls++
	return []domain.Producto{{ID: 1, TipoPizza: "Muzza", Precio: 4000}}, nil
}

func TestCachedProductService_CachesAndInvalidatesOnMutation(t *testing.T) {
	// Arrange
	repo := &countingProductRepo{}
	cache := NewCatalogCache(30 * time.Second)
	svc := NewCachedProductService(&fakeTxManager{}, repo, cache)

	// Act: two consecutive reads -> only 1 DB call
	_, _ = svc.ListProducts(context.Background())
	_, _ = svc.ListProducts(context.Background())
	if repo.listCalls != 1 {
		t.Fatalf("expected 1 DB call before invalidation, got %d", repo.listCalls)
	}

	// Act: mutation invalidates cache -> next read hits DB again
	_, _ = svc.CreateProduct(context.Background(), &domain.CreateProductRequest{TipoPizza: "Napo", Precio: 4500})
	_, _ = svc.ListProducts(context.Background())
	if repo.listCalls != 2 {
		t.Errorf("expected 2 DB calls after invalidation, got %d", repo.listCalls)
	}
}

func TestSaleService_GetVendorDashboard(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{
		vendorSummary: &domain.VendorSummary{VentasTotales: 4, VentasPagadas: 3, VentasSinPagar: 1, Pagado: 9000, Deuda: 3000},
	}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{id: 2}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act
	dash, err := svc.GetVendorDashboard(context.Background(), 2, 10, 0, "")

	// Assert
	if err != nil {
		t.Fatalf("GetVendorDashboard() error = %v", err)
	}
	if dash.Vendedor.ID != 2 || dash.Resumen.VentasTotales != 4 || dash.Resumen.VentasSinPagar != 1 {
		t.Errorf("unexpected dashboard: %+v", dash)
	}
}

func TestSaleService_GetAllSales_SearchesCustomerAcrossPages(t *testing.T) {
	// Arrange
	saleRepo := &mockSaleRepo{
		allSales: []domain.VentaStats{
			{ID: 1, Cliente: "Carlos Gómez"},
			{ID: 2, Cliente: "Lucía Fernández"},
			{ID: 3, Cliente: "Ana Lucía Ruiz"},
		},
	}
	svc := NewSaleService(&fakeTxManager{}, saleRepo, &mockProductRepo{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockDonationRepo{})

	// Act: accent-insensitive search
	found, err := svc.GetAllSales(context.Background(), 10, 0, "", "lucia")

	// Assert
	if err != nil {
		t.Fatalf("GetAllSales() error = %v", err)
	}
	if len(found) != 2 || found[0].ID != 2 || found[1].ID != 3 {
		t.Errorf("expected sales #2 and #3, got %+v", found)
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

type mockConfigRepo struct {
	cfg domain.EventConfig
}

func (m *mockConfigRepo) GetEventConfig(ctx context.Context) (domain.EventConfig, error) {
	return m.cfg, nil
}

func (m *mockConfigRepo) SaveEventConfig(ctx context.Context, cfg domain.EventConfig) error {
	m.cfg = cfg
	return nil
}

func TestDataService_UpdateEventConfig_PartialMerge(t *testing.T) {
	// Arrange
	repo := &mockConfigRepo{
		cfg: domain.EventConfig{
			FechaEntrega:            "2026-07-18",
			LugarRetiro:             "Parroquia San Juan",
			VentasHabilitadas:       true,
			EdicionVentasHabilitada: true,
			DonacionesHabilitadas:   true,
			MensajeCierre:           "Cierre general",
		},
	}
	svc := NewDataService(&fakeTxManager{}, &mockVendorRepo{}, &mockCustomerRepo{}, &mockProductRepo{}, nil, repo)
	disabled := false

	// Act: toggle ONLY ventas_habilitadas off
	updated, err := svc.UpdateEventConfig(context.Background(), &domain.UpdateEventConfigRequest{
		VentasHabilitadas: &disabled,
	})

	// Assert: other fields remain intact
	if err != nil {
		t.Fatalf("UpdateEventConfig() error = %v", err)
	}
	if updated.VentasHabilitadas {
		t.Error("expected VentasHabilitadas = false")
	}
	if updated.FechaEntrega != "2026-07-18" || updated.LugarRetiro != "Parroquia San Juan" {
		t.Errorf("delivery fields were unexpectedly overwritten: %+v", updated)
	}
	if !updated.EdicionVentasHabilitada || !updated.DonacionesHabilitadas {
		t.Errorf("unrelated toggles were unexpectedly modified: %+v", updated)
	}
	if updated.MensajeCierre != "Cierre general" {
		t.Errorf("MensajeCierre = %q, want %q", updated.MensajeCierre, "Cierre general")
	}
}
