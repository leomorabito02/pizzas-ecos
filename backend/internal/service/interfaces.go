package service

import (
	"context"

	"pizzas-ecos/internal/domain"
)

// SaleService defines business operations for sales and statistics.
type SaleService interface {
	CreateSale(ctx context.Context, req *domain.CreateSaleRequest) (int, error)
	UpdateSale(ctx context.Context, ventaID int, req *domain.UpdateSaleRequest) error
	GetStatistics(ctx context.Context, limit, offset int) (map[string]interface{}, error)
	GetSaleByID(ctx context.Context, ventaID, vendedorID int) (*domain.VentaStats, error)
	GetAllSales(ctx context.Context, limit, offset int, vendedor, cliente string) ([]domain.VentaStats, error)
	GetDeliveries(ctx context.Context, query, estado, tipoEntrega string) (*domain.DeliveriesResponse, error)
	GetVendorDashboard(ctx context.Context, vendedorID, limit, offset int, cliente string) (*domain.VendorDashboardResponse, error)
}

// ProductService defines business operations for products and combos.
type ProductService interface {
	ListProducts(ctx context.Context) ([]domain.Producto, error)
	CreateProduct(ctx context.Context, req *domain.CreateProductRequest) (int64, error)
	UpdateProduct(ctx context.Context, id int, req *domain.UpdateProductRequest) error
	DeleteProduct(ctx context.Context, id int) error
}

// VendorService defines business operations for vendors.
type VendorService interface {
	ListVendors(ctx context.Context) ([]domain.Vendedor, error)
	CreateVendor(ctx context.Context, nombre string) (int64, error)
	UpdateVendor(ctx context.Context, id int, nombre string) error
	DeleteVendor(ctx context.Context, id int) error
}

// UserService defines business operations for system users.
type UserService interface {
	ListUsers(ctx context.Context) ([]domain.User, error)
	CreateUser(ctx context.Context, username, password, role string) (int, error)
	UpdateUser(ctx context.Context, actorID, id int, username, password, role string, activo *bool) error
	SetUserActive(ctx context.Context, actorID, id int, activo bool) error
	DeleteUser(ctx context.Context, actorID, id int) error
}

// AuditService defines persistence and query operations for audit logs.
type AuditService interface {
	Record(ctx context.Context, entry *domain.AuditLog)
	ListLogs(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error)
}

// AuthService defines authentication and token issuance operations.
type AuthService interface {
	Login(ctx context.Context, username, password string) (*domain.LoginResponse, error)
}

// DataService defines bootstrap data, event settings, and administrative reset operations.
type DataService interface {
	GetInitialData(ctx context.Context) (*domain.DataResponse, error)
	GetEventConfig(ctx context.Context) (domain.EventConfig, error)
	UpdateEventConfig(ctx context.Context, req *domain.UpdateEventConfigRequest) (domain.EventConfig, error)
	ClearDatabase(ctx context.Context) error
}

// DonationService defines business operations for monetary donations.
type DonationService interface {
	CreateDonation(ctx context.Context, req *domain.CreateDonationRequest) (int, error)
	ListDonations(ctx context.Context, limit, offset int) ([]domain.Donacion, error)
	DeleteDonation(ctx context.Context, id int) error
}
