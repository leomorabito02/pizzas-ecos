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

type stubSaleService struct {
	createFn func(ctx context.Context, req *domain.CreateSaleRequest) (int, error)
}

func (s *stubSaleService) CreateSale(ctx context.Context, req *domain.CreateSaleRequest) (int, error) {
	if s.createFn != nil {
		return s.createFn(ctx, req)
	}
	return 1, nil
}
func (s *stubSaleService) UpdateSale(ctx context.Context, ventaID int, req *domain.UpdateSaleRequest) error {
	return nil
}
func (s *stubSaleService) GetStatistics(ctx context.Context, limit, offset int) (map[string]interface{}, error) {
	return map[string]interface{}{}, nil
}
func (s *stubSaleService) GetSaleByID(ctx context.Context, ventaID, vendedorID int) (*domain.VentaStats, error) {
	return &domain.VentaStats{ID: ventaID, Cliente: "Ana"}, nil
}
func (s *stubSaleService) GetAllSales(ctx context.Context, limit, offset int, vendedor, cliente string) ([]domain.VentaStats, error) {
	return []domain.VentaStats{}, nil
}
func (s *stubSaleService) GetDeliveries(ctx context.Context, query, estado, tipoEntrega string) (*domain.DeliveriesResponse, error) {
	return &domain.DeliveriesResponse{Ventas: []domain.VentaStats{}}, nil
}
func (s *stubSaleService) GetVendorDashboard(ctx context.Context, vendedorID, limit, offset int, cliente string) (*domain.VendorDashboardResponse, error) {
	return &domain.VendorDashboardResponse{
		Vendedor: domain.Vendedor{ID: vendedorID, Nombre: "Juan"},
		Ventas:   []domain.VentaStats{},
		Clientes: []domain.Cliente{},
	}, nil
}

func TestSaleController_Create_RejectsUnknownFields(t *testing.T) {
	// Arrange
	ctrl := NewSaleController(&stubSaleService{})
	body := `{"vendedor":"Juan","cliente":"Ana","items":[{"product_id":1,"cantidad":1}],"payment_method":"efectivo","is_admin":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ventas", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	// Act
	ctrl.Create(rec, req)

	// Assert
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 when unknown field is sent", rec.Code)
	}
}

func TestSaleController_Create_ValidRequest(t *testing.T) {
	// Arrange
	ctrl := NewSaleController(&stubSaleService{
		createFn: func(ctx context.Context, req *domain.CreateSaleRequest) (int, error) {
			return 42, nil
		},
	})
	body := `{"vendedor":"Juan Pérez","cliente":"María García","items":[{"product_id":1,"cantidad":2,"precio":1000}],"payment_method":"efectivo","estado":"pagada","tipo_entrega":"retiro"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ventas", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	// Act
	ctrl.Create(rec, req)

	// Assert
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201, body=%s", rec.Code, rec.Body.String())
	}
}

func TestSaleController_GetByVendor(t *testing.T) {
	// Arrange
	ctrl := NewSaleController(&stubSaleService{})

	// Invalid vendor_id -> 400
	badRec := httptest.NewRecorder()
	ctrl.GetByVendor(badRec, httptest.NewRequest(http.MethodGet, "/api/v1/ventas/vendedor?vendedor_id=abc", nil))
	if badRec.Code != http.StatusBadRequest {
		t.Errorf("invalid vendedor_id status = %d, want 400", badRec.Code)
	}

	// Valid vendor_id -> 200
	okRec := httptest.NewRecorder()
	ctrl.GetByVendor(okRec, httptest.NewRequest(http.MethodGet, "/api/v1/ventas/vendedor?vendedor_id=3&limit=10&page=1", nil))
	if okRec.Code != http.StatusOK {
		t.Errorf("valid vendedor_id status = %d, want 200", okRec.Code)
	}
}

type stubPinger struct {
	err error
}

func (s stubPinger) PingContext(ctx context.Context) error { return s.err }

func TestDataController_HealthReady(t *testing.T) {
	// Arrange & Act: DB healthy -> 200
	okCtrl := NewDataController(nil).WithDBPinger(stubPinger{err: nil})
	okRec := httptest.NewRecorder()
	okCtrl.HealthReady(okRec, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))
	if okRec.Code != http.StatusOK {
		t.Errorf("healthy DB status = %d, want 200", okRec.Code)
	}

	// Arrange & Act: DB down -> 503
	downCtrl := NewDataController(nil).WithDBPinger(stubPinger{err: errors.New("connection refused")})
	downRec := httptest.NewRecorder()
	downCtrl.HealthReady(downRec, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))
	if downRec.Code != http.StatusServiceUnavailable {
		t.Errorf("down DB status = %d, want 503", downRec.Code)
	}
}
