package repository

import (
	"context"
	"database/sql"

	"pizzas-ecos/internal/domain"
)

// DBTX abstracts *sql.DB and *sql.Tx so repository methods seamlessly join active transactions.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
}

// TxManager executes a function within an atomic SQL transaction propagated via context.
type TxManager interface {
	WithTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

// SaleRepository handles persistence for sales, line items, and sales statistics.
type SaleRepository interface {
	InsertSale(ctx context.Context, clienteID *int, vendedorID int, total float64, paymentMethod, estado, tipoEntrega string) (int, error)
	InsertSaleDetail(ctx context.Context, ventaID int, item domain.ProductItem) error
	UpdateSaleHeader(ctx context.Context, ventaID int, estado, paymentMethod, tipoEntrega string, expectedVersion *int) error
	UpdateSaleCustomer(ctx context.Context, ventaID, clienteID int) error
	DeleteSaleDetails(ctx context.Context, ventaID int, detailIDs []int) error
	UpdateSaleDetail(ctx context.Context, ventaID, detailID, cantidad int, subtotal float64) error
	RecalculateSaleTotal(ctx context.Context, ventaID int) (float64, error)
	BelongsToVendor(ctx context.Context, ventaID, vendedorID int) (bool, error)
	GetVendorIDBySaleID(ctx context.Context, ventaID int) (int, error)
	GetSaleByID(ctx context.Context, ventaID int) (*domain.VentaStats, error)
	GetAllSales(ctx context.Context, includeCancelled bool, limit, offset, vendedorID int) ([]domain.VentaStats, error)
	GetSummary(ctx context.Context) (map[string]interface{}, error)
	GetVendorsWithStats(ctx context.Context) ([]map[string]interface{}, error)
	GetVendorSummary(ctx context.Context, vendedorID int) (*domain.VendorSummary, error)
}

// ProductRepository handles persistence for products and combo components.
type ProductRepository interface {
	ListActive(ctx context.Context) ([]domain.Producto, error)
	GetActivePrice(ctx context.Context, productID int) (float64, error)
	Create(ctx context.Context, req *domain.CreateProductRequest) (int64, error)
	Update(ctx context.Context, id int, req *domain.UpdateProductRequest) error
	SoftDelete(ctx context.Context, id int) error
}

// VendorRepository handles persistence for encrypted sales vendors.
type VendorRepository interface {
	List(ctx context.Context) ([]domain.Vendedor, error)
	GetByID(ctx context.Context, id int) (*domain.Vendedor, error)
	GetIDByName(ctx context.Context, name string) (int, error)
	Create(ctx context.Context, name string) (int64, error)
	Update(ctx context.Context, id int, name string) error
	Delete(ctx context.Context, id int) error
}

// CustomerRepository handles persistence for encrypted customers scoped per vendor and phone.
type CustomerRepository interface {
	GetByVendor(ctx context.Context) (map[string][]domain.Cliente, error)
	GetByVendorID(ctx context.Context, vendedorID int) ([]domain.Cliente, error)
	GetByVendorNameAndPhone(ctx context.Context, vendedorID int, name string, phone int) (id int, found bool, err error)
	Create(ctx context.Context, vendedorID int, name string, phone *int) (int, error)
}

// UserRepository handles persistence for encrypted users and password hashes.
type UserRepository interface {
	List(ctx context.Context) ([]domain.User, error)
	GetByID(ctx context.Context, id int) (*domain.User, error)
	GetByUsername(ctx context.Context, username string) (user *domain.User, passwordHash string, err error)
	ExistsByUsername(ctx context.Context, username string) (bool, error)
	IsActive(ctx context.Context, id int) (bool, error)
	CountActiveByRole(ctx context.Context, role string) (int, error)
	UpdateLastLogin(ctx context.Context, id int) error
	Create(ctx context.Context, username, passwordHash, role string) (int, error)
	Update(ctx context.Context, id int, username, passwordHash, role string, activo *bool) error
	SetActive(ctx context.Context, id int, activo bool) error
	Delete(ctx context.Context, id int) error
}

// AuditRepository handles persistence and querying of immutable audit logs.
type AuditRepository interface {
	Record(ctx context.Context, entry *domain.AuditLog) error
	List(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error)
}

// AdminRepository handles administrative maintenance operations.
type AdminRepository interface {
	ClearOperationalData(ctx context.Context) error
}

// ConfigRepository handles persistence for global event configuration settings.
type ConfigRepository interface {
	GetEventConfig(ctx context.Context) (domain.EventConfig, error)
	SaveEventConfig(ctx context.Context, cfg domain.EventConfig) error
}

// DonationRepository handles persistence for monetary donations.
type DonationRepository interface {
	Create(ctx context.Context, req *domain.CreateDonationRequest) (int, error)
	List(ctx context.Context, limit, offset int) ([]domain.Donacion, error)
	GetSummary(ctx context.Context) (domain.DonationSummary, error)
	Delete(ctx context.Context, id int) error
}
