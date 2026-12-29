package controller

import (
	"bytes"
	"context"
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
func (s *stubSaleService) GetAllSales(ctx context.Context, limit, offset int, vendedor string) ([]domain.VentaStats, error) {
	return []domain.VentaStats{}, nil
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
