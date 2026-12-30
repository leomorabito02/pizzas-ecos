package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"pizzas-ecos/internal/domain"
)

func TestPostgresCustomerRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresCustomerRepository(db, cryptoSvc, 5*time.Second)

	encVendor, _ := cryptoSvc.Encrypt("Leo")
	encClient, _ := cryptoSvc.Encrypt("María")
	encPhone, _ := cryptoSvc.Encrypt("1122334455")

	mock.ExpectQuery("SELECT").
		WillReturnRows(sqlmock.NewRows([]string{"vendedor", "id", "nombre", "telefono"}).
			AddRow(encVendor, 1, encClient, encPhone))
	byVendor, err := repo.GetByVendor(context.Background())
	if err != nil || len(byVendor["Leo"]) != 1 || byVendor["Leo"][0].Telefono != 1122334455 {
		t.Fatalf("GetByVendor = (%+v, %v)", byVendor, err)
	}

	mock.ExpectQuery("SELECT c.id, c.nombre").
		WillReturnRows(sqlmock.NewRows([]string{"id", "nombre", "telefono"}).
			AddRow(1, encClient, encPhone))
	byID, err := repo.GetByVendorID(context.Background(), 1)
	if err != nil || len(byID) != 1 || byID[0].Nombre != "María" {
		t.Fatalf("GetByVendorID = (%+v, %v)", byID, err)
	}

	// GetByVendorNameAndPhone: exact phone hash match
	pHash := cryptoSvc.HMACField("1122334455")
	mock.ExpectQuery("SELECT id, COALESCE\\(telefono").
		WillReturnRows(sqlmock.NewRows([]string{"id", "telefono", "telefono_hash"}).
			AddRow(1, encPhone, pHash))
	id, found, err := repo.GetByVendorNameAndPhone(context.Background(), 1, "María", 1122334455)
	if err != nil || !found || id != 1 {
		t.Fatalf("GetByVendorNameAndPhone = (%d, %v, %v)", id, found, err)
	}

	// GetByVendorNameAndPhone: lazy backfill
	mock.ExpectQuery("SELECT id, COALESCE\\(telefono").
		WillReturnRows(sqlmock.NewRows([]string{"id", "telefono", "telefono_hash"}).
			AddRow(2, encPhone, ""))
	mock.ExpectExec("UPDATE clientes SET telefono_hash").WillReturnResult(sqlmock.NewResult(0, 1))
	id2, found2, err2 := repo.GetByVendorNameAndPhone(context.Background(), 1, "María", 1122334455)
	if err2 != nil || !found2 || id2 != 2 {
		t.Fatalf("GetByVendorNameAndPhone backfill = (%d, %v, %v)", id2, found2, err2)
	}

	// Create
	phone := 1122334455
	mock.ExpectQuery("INSERT INTO clientes").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(3))
	newID, err := repo.Create(context.Background(), 1, "María", &phone)
	if err != nil || newID != 3 {
		t.Fatalf("Create = (%d, %v)", newID, err)
	}
}

func TestPostgresSaleRepository_Mutations(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresSaleRepository(db, cryptoSvc, 5*time.Second)
	clientID := 2
	ver := 1

	mock.ExpectQuery("INSERT INTO ventas").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
	id, err := repo.InsertSale(context.Background(), &clientID, 1, 5000, "efectivo", "pagada", "retiro")
	if err != nil || id != 10 {
		t.Fatalf("InsertSale = (%d, %v)", id, err)
	}

	mock.ExpectExec("INSERT INTO detalle_ventas").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.InsertSaleDetail(context.Background(), 10, domain.ProductItem{ProductID: 1, Cantidad: 2, Precio: 2500, Total: 5000}); err != nil {
		t.Fatalf("InsertSaleDetail error = %v", err)
	}

	mock.ExpectExec("UPDATE ventas").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateSaleHeader(context.Background(), 10, "entregada", "efectivo", "retiro", &ver); err != nil {
		t.Fatalf("UpdateSaleHeader error = %v", err)
	}

	// Optimistic locking conflict when 0 rows updated
	mock.ExpectExec("UPDATE ventas").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	if err := repo.UpdateSaleHeader(context.Background(), 10, "entregada", "efectivo", "retiro", &ver); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	mock.ExpectExec("UPDATE ventas SET cliente_id").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateSaleCustomer(context.Background(), 10, 2); err != nil {
		t.Fatalf("UpdateSaleCustomer error = %v", err)
	}

	mock.ExpectExec("DELETE FROM detalle_ventas").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.DeleteSaleDetails(context.Background(), 10, []int{5}); err != nil {
		t.Fatalf("DeleteSaleDetails error = %v", err)
	}

	mock.ExpectExec("UPDATE detalle_ventas").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateSaleDetail(context.Background(), 10, 5, 3, 7500); err != nil {
		t.Fatalf("UpdateSaleDetail error = %v", err)
	}

	mock.ExpectQuery("SELECT COALESCE\\(SUM\\(subtotal\\), 0\\) FROM detalle_ventas").WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(7500.0))
	mock.ExpectExec("UPDATE ventas SET total").WillReturnResult(sqlmock.NewResult(0, 1))
	if total, err := repo.RecalculateSaleTotal(context.Background(), 10); err != nil || total != 7500.0 {
		t.Fatalf("RecalculateSaleTotal = (%v, %v)", total, err)
	}

	mock.ExpectQuery("SELECT vendedor_id FROM ventas").WillReturnRows(sqlmock.NewRows([]string{"vendedor_id"}).AddRow(1))
	if belongs, err := repo.BelongsToVendor(context.Background(), 10, 1); err != nil || !belongs {
		t.Fatalf("BelongsToVendor = (%v, %v)", belongs, err)
	}

	mock.ExpectQuery("SELECT vendedor_id FROM ventas").WillReturnRows(sqlmock.NewRows([]string{"vendedor_id"}).AddRow(1))
	if vID, err := repo.GetVendorIDBySaleID(context.Background(), 10); err != nil || vID != 1 {
		t.Fatalf("GetVendorIDBySaleID = (%d, %v)", vID, err)
	}
}

func TestPostgresSaleRepository_Queries(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresSaleRepository(db, cryptoSvc, 5*time.Second)

	encVendor, _ := cryptoSvc.Encrypt("Leo")
	encClient, _ := cryptoSvc.Encrypt("Ana")
	encPhone, _ := cryptoSvc.Encrypt("1155556666")
	now := time.Now()

	// GetAllSales
	mock.ExpectQuery("SELECT v.id, ve.nombre").
		WillReturnRows(sqlmock.NewRows([]string{"id", "vendedor", "cliente", "telefono", "total", "payment_method", "estado", "tipo_entrega", "version", "created_at"}).
			AddRow(10, encVendor, encClient, encPhone, 5000.0, "efectivo", "sin_pagar", "retiro", 1, now))
	mock.ExpectQuery("SELECT dv.venta_id").
		WillReturnRows(sqlmock.NewRows([]string{"venta_id", "id", "producto_id", "cantidad", "tipo_pizza", "precio"}).
			AddRow(10, 1, 2, 2, "Muzza", 2500.0))
	sales, err := repo.GetAllSales(context.Background(), false, 10, 0, 0)
	if err != nil || len(sales) != 1 || len(sales[0].Items) != 1 {
		t.Fatalf("GetAllSales = (%+v, %v)", sales, err)
	}

	// GetSaleByID
	mock.ExpectQuery("SELECT v.id, ve.nombre").
		WillReturnRows(sqlmock.NewRows([]string{"id", "vendedor", "cliente", "telefono", "total", "payment_method", "estado", "tipo_entrega", "version", "created_at"}).
			AddRow(10, encVendor, encClient, encPhone, 5000.0, "efectivo", "sin_pagar", "retiro", 1, now))
	mock.ExpectQuery("SELECT dv.id, dv.producto_id").
		WillReturnRows(sqlmock.NewRows([]string{"id", "producto_id", "cantidad", "tipo_pizza", "precio"}).
			AddRow(1, 2, 2, "Muzza", 2500.0))
	sale, err := repo.GetSaleByID(context.Background(), 10)
	if err != nil || sale.Vendedor != "Leo" || len(sale.Items) != 1 {
		t.Fatalf("GetSaleByID = (%+v, %v)", sale, err)
	}

	// GetSummary
	mock.ExpectQuery("SELECT").WillReturnRows(
		sqlmock.NewRows([]string{"ef", "tr", "pend", "total", "sin_pagar", "pagadas", "entregadas", "totales"}).
			AddRow(3000.0, 2000.0, 1000.0, 5000.0, 1, 2, 1, 3),
	)
	mock.ExpectQuery("SELECT").WillReturnRows(
		sqlmock.NewRows([]string{"delivery", "retiro"}).AddRow(1, 2),
	)
	mock.ExpectQuery("SELECT").WillReturnRows(
		sqlmock.NewRows([]string{"nombre", "cantidad", "precio", "es_combo"}).AddRow("Muzza", 2, 2500.0, false),
	)
	mock.ExpectQuery("SELECT").WillReturnRows(
		sqlmock.NewRows([]string{"nombre", "cantidad"}).AddRow("Muzza", 2),
	)
	summary, err := repo.GetSummary(context.Background())
	if err != nil || summary["total_cobrado"] != 5000.0 {
		t.Fatalf("GetSummary = (%+v, %v)", summary, err)
	}

	// GetVendorsWithStats
	mock.ExpectQuery("SELECT id, nombre FROM vendedores").WillReturnRows(sqlmock.NewRows([]string{"id", "nombre"}).AddRow(1, encVendor))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id", "cant", "deuda", "de", "dt", "pagado", "pe", "pt", "total"}).AddRow(1, 1, 1000.0, 1000.0, 0.0, 5000.0, 5000.0, 0.0, 6000.0))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"vendedor_id", "tipo_pizza", "cantidad", "es_combo"}).AddRow(1, "Muzza", 2, false))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"vendedor_id", "nombre", "cantidad"}).AddRow(1, "Muzza", 2))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"vendedor_id", "cliente", "payment_method", "total"}).AddRow(1, encClient, "efectivo", 1000.0))
	vStats, err := repo.GetVendorsWithStats(context.Background())
	if err != nil || len(vStats) != 1 || vStats[0]["nombre"] != "Leo" {
		t.Fatalf("GetVendorsWithStats = (%+v, %v)", vStats, err)
	}

	// GetVendorSummary
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{
		"vt", "vsp", "vp", "ve", "td", "tr", "deuda", "de", "dt", "pagado", "pe", "pt", "total",
	}).AddRow(3, 1, 2, 1, 1, 2, 1000.0, 1000.0, 0.0, 5000.0, 5000.0, 0.0, 6000.0))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"nombre", "cantidad"}).AddRow("Muzza", 2))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"nombre", "cantidad"}).AddRow("Muzza", 2))
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id", "cliente", "payment_method", "total"}).AddRow(10, encClient, "efectivo", 1000.0))
	vSum, err := repo.GetVendorSummary(context.Background(), 1)
	if err != nil || vSum.VentasTotales != 3 || len(vSum.Deudores) != 1 {
		t.Fatalf("GetVendorSummary = (%+v, %v)", vSum, err)
	}
}
