package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

func newTestCrypto(t *testing.T) *security.CryptoService {
	t.Helper()
	encKey := make([]byte, 32)
	hmacKey := make([]byte, 32)
	for i := range encKey {
		encKey[i] = byte(i + 1)
		hmacKey[i] = byte(i + 33)
	}
	svc, err := security.NewCryptoService(encKey, hmacKey)
	if err != nil {
		t.Fatalf("NewCryptoService: %v", err)
	}
	return svc
}

func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, mock
}

func TestSQLTxManager_WithTx(t *testing.T) {
	// Arrange: commit path
	db, mock := newMockDB(t)
	mgr := NewSQLTxManager(db, 5*time.Second)
	mock.ExpectBegin()
	mock.ExpectCommit()

	// Act
	err := mgr.WithTx(context.Background(), func(txCtx context.Context) error {
		if _, ok := txCtx.Value(txCtxKey{}).(*sql.Tx); !ok {
			t.Error("expected *sql.Tx in context")
		}
		return nil
	})

	// Assert
	if err != nil {
		t.Fatalf("WithTx commit error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}

	// Arrange: rollback path
	mock.ExpectBegin()
	mock.ExpectRollback()
	wantErr := errors.New("boom")

	// Act
	err = mgr.WithTx(context.Background(), func(txCtx context.Context) error {
		return wantErr
	})

	// Assert
	if !errors.Is(err, wantErr) {
		t.Errorf("WithTx rollback err = %v, want %v", err, wantErr)
	}
}

func TestPostgresAdminRepository_ClearOperationalData(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	repo := NewPostgresAdminRepository(db, 5*time.Second)
	mock.ExpectExec("DELETE FROM detalle_ventas").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM ventas").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM clientes").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM vendedores").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM productos").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM donaciones").WillReturnError(&pq.Error{Code: pq.ErrorCode(pgUndefinedTableCode)})

	// Act
	err := repo.ClearOperationalData(context.Background())

	// Assert
	if err != nil {
		t.Fatalf("ClearOperationalData error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestPostgresAuditRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	repo := NewPostgresAuditRepository(db, 5*time.Second)
	uid := 1

	mock.ExpectExec("INSERT INTO audit_logs").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.Record(context.Background(), &domain.AuditLog{
		UsuarioID: &uid,
		Username:  "admin",
		Rol:       "superadmin",
		Accion:    "LOGIN_SUCCESS",
		Entidad:   "auth",
		Detalles:  map[string]interface{}{"ip": "127.0.0.1"},
		Resultado: "ok",
	}); err != nil {
		t.Fatalf("Record error = %v", err)
	}

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "usuario_id", "username", "rol", "accion", "entidad", "entidad_id",
		"detalles", "ip", "user_agent", "resultado", "created_at",
	}).AddRow(1, 1, "admin", "superadmin", "LOGIN_SUCCESS", "auth", "1", []byte(`{"ok":true}`), "127.0.0.1", "test", "ok", now)
	mock.ExpectQuery("SELECT id, usuario_id").WillReturnRows(rows)

	// Act
	logs, err := repo.List(context.Background(), domain.AuditLogFilter{
		UsuarioID: 1,
		Accion:    "LOGIN_SUCCESS",
		Entidad:   "auth",
		Limit:     10,
		Offset:    0,
	})

	// Assert
	if err != nil || len(logs) != 1 || logs[0].Detalles["ok"] != true {
		t.Fatalf("List = (%+v, %v)", logs, err)
	}
}

func TestPostgresConfigRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	repo := NewPostgresConfigRepository(db, 5*time.Second)
	rows := sqlmock.NewRows([]string{"clave", "valor"}).
		AddRow(configKeyFechaEntrega, "2026-07-18").
		AddRow(configKeyLugarRetiro, "Parroquia").
		AddRow(configKeyVentasHab, "false").
		AddRow(configKeyEdicionHab, "true").
		AddRow(configKeyDonacionesHab, "true").
		AddRow(configKeyMensajeCierre, "Cerrado")
	mock.ExpectQuery("SELECT clave, valor FROM configuracion").WillReturnRows(rows)

	// Act
	cfg, err := repo.GetEventConfig(context.Background())

	// Assert
	if err != nil || cfg.FechaEntrega != "2026-07-18" || cfg.VentasHabilitadas {
		t.Fatalf("GetEventConfig = (%+v, %v)", cfg, err)
	}

	// SaveEventConfig
	for i := 0; i < 6; i++ {
		mock.ExpectExec("INSERT INTO configuracion").WillReturnResult(sqlmock.NewResult(1, 1))
	}
	if err := repo.SaveEventConfig(context.Background(), cfg); err != nil {
		t.Fatalf("SaveEventConfig error = %v", err)
	}
}

func TestPostgresIdempotencyRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	repo := NewPostgresIdempotencyRepository(db, 5*time.Second)

	mock.ExpectQuery("SELECT status_code, response_body FROM idempotency_keys").
		WillReturnRows(sqlmock.NewRows([]string{"status_code", "response_body"}).AddRow(201, []byte(`{"id":9}`)))

	// Act
	status, body, found, err := repo.Get(context.Background(), "key-1234", "POST /api/v1/ventas")

	// Assert
	if err != nil || !found || status != 201 || string(body) != `{"id":9}` {
		t.Fatalf("Get = (%d, %q, %v, %v)", status, body, found, err)
	}

	mock.ExpectExec("INSERT INTO idempotency_keys").WillReturnResult(sqlmock.NewResult(1, 1))
	if err := repo.Save(context.Background(), "key-1234", "POST /api/v1/ventas", 201, []byte(`{"id":9}`)); err != nil {
		t.Fatalf("Save error = %v", err)
	}
}

func TestPostgresProductRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	repo := NewPostgresProductRepository(db, 5*time.Second)
	now := time.Now()

	mock.ExpectQuery("SELECT id, tipo_pizza").WillReturnRows(
		sqlmock.NewRows([]string{"id", "tipo_pizza", "descripcion", "precio", "activo", "es_combo", "created_at"}).
			AddRow(1, "Muzza", "Clásica", 5000.0, true, false, now).
			AddRow(2, "Combo", "2x", 9000.0, true, true, now),
	)
	mock.ExpectQuery("SELECT combo_id, producto_id, cantidad").WillReturnRows(
		sqlmock.NewRows([]string{"combo_id", "producto_id", "cantidad"}).AddRow(2, 1, 2),
	)

	// Act
	prods, err := repo.ListActive(context.Background())

	// Assert
	if err != nil || len(prods) != 2 || len(prods[1].Componentes) != 1 {
		t.Fatalf("ListActive = (%+v, %v)", prods, err)
	}

	mock.ExpectQuery("SELECT precio FROM productos").WillReturnRows(sqlmock.NewRows([]string{"precio"}).AddRow(5000.0))
	if price, err := repo.GetActivePrice(context.Background(), 1); err != nil || price != 5000.0 {
		t.Fatalf("GetActivePrice = (%v, %v)", price, err)
	}

	mock.ExpectQuery("INSERT INTO productos").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(3))
	if id, err := repo.Create(context.Background(), &domain.CreateProductRequest{TipoPizza: "Napo", Precio: 5500}); err != nil || id != 3 {
		t.Fatalf("Create = (%d, %v)", id, err)
	}

	mock.ExpectExec("UPDATE productos").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM combo_productos").WillReturnResult(sqlmock.NewResult(0, 0))
	if err := repo.Update(context.Background(), 3, &domain.UpdateProductRequest{TipoPizza: "Napo", Precio: 6000, Activo: true}); err != nil {
		t.Fatalf("Update error = %v", err)
	}

	mock.ExpectExec("UPDATE productos SET activo = FALSE").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.SoftDelete(context.Background(), 3); err != nil {
		t.Fatalf("SoftDelete error = %v", err)
	}
}

func TestPostgresVendorRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresVendorRepository(db, cryptoSvc, 5*time.Second)
	encName, _ := cryptoSvc.Encrypt("Juan Pérez")

	mock.ExpectQuery("SELECT id, nombre FROM vendedores ORDER BY nombre").
		WillReturnRows(sqlmock.NewRows([]string{"id", "nombre"}).AddRow(1, encName))
	list, err := repo.List(context.Background())
	if err != nil || len(list) != 1 || list[0].Nombre != "Juan Pérez" {
		t.Fatalf("List = (%+v, %v)", list, err)
	}

	mock.ExpectQuery("SELECT id, nombre FROM vendedores WHERE id").
		WillReturnRows(sqlmock.NewRows([]string{"id", "nombre"}).AddRow(1, encName))
	v, err := repo.GetByID(context.Background(), 1)
	if err != nil || v.Nombre != "Juan Pérez" {
		t.Fatalf("GetByID = (%+v, %v)", v, err)
	}

	mock.ExpectQuery("SELECT id FROM vendedores WHERE nombre_hash").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	if id, err := repo.GetIDByName(context.Background(), "Juan Pérez"); err != nil || id != 1 {
		t.Fatalf("GetIDByName = (%d, %v)", id, err)
	}

	mock.ExpectQuery("INSERT INTO vendedores").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	if id, err := repo.Create(context.Background(), "Ana"); err != nil || id != 2 {
		t.Fatalf("Create = (%d, %v)", id, err)
	}

	mock.ExpectExec("UPDATE vendedores").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Update(context.Background(), 2, "Ana M"); err != nil {
		t.Fatalf("Update error = %v", err)
	}

	mock.ExpectExec("DELETE FROM vendedores").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Delete(context.Background(), 2); err != nil {
		t.Fatalf("Delete error = %v", err)
	}
}

func TestPostgresDonationRepository(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresDonationRepository(db, cryptoSvc, 5*time.Second)
	encName, _ := cryptoSvc.Encrypt("Laura")
	encTel, _ := cryptoSvc.Encrypt("1122334455")

	mock.ExpectQuery("INSERT INTO donaciones").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
	id, err := repo.Create(context.Background(), &domain.CreateDonationRequest{Nombre: "Laura", Telefono: 1122334455, Monto: 3000, PaymentMethod: "efectivo"})
	if err != nil || id != 5 {
		t.Fatalf("Create = (%d, %v)", id, err)
	}

	mock.ExpectQuery("SELECT id, COALESCE\\(nombre").
		WillReturnRows(sqlmock.NewRows([]string{"id", "nombre", "telefono", "monto", "payment_method", "estado", "created_at"}).
			AddRow(5, encName, encTel, 3000.0, "efectivo", "pagada", time.Now()))
	list, err := repo.List(context.Background(), 10, 0)
	if err != nil || len(list) != 1 || list[0].Nombre != "Laura" {
		t.Fatalf("List = (%+v, %v)", list, err)
	}

	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"count", "ef", "tr", "total"}).AddRow(1, 3000.0, 0.0, 3000.0))
	summary, err := repo.GetSummary(context.Background())
	if err != nil || summary.Total != 3000.0 {
		t.Fatalf("GetSummary = (%+v, %v)", summary, err)
	}

	mock.ExpectExec("DELETE FROM donaciones").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Delete(context.Background(), 5); err != nil {
		t.Fatalf("Delete error = %v", err)
	}
}

func TestPostgresUserRepository_Reads(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresUserRepository(db, cryptoSvc, 5*time.Second)
	encUser, _ := cryptoSvc.Encrypt("admin01")
	now := time.Now()

	mock.ExpectQuery("SELECT id, username, rol").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "rol", "activo", "created_at", "last_login_at"}).
			AddRow(1, encUser, "superadmin", true, now, now))
	users, err := repo.List(context.Background())
	if err != nil || len(users) != 1 || users[0].Username != "admin01" {
		t.Fatalf("List = (%+v, %v)", users, err)
	}

	mock.ExpectQuery("SELECT id, username, rol").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "rol", "activo", "created_at", "last_login_at"}).
			AddRow(1, encUser, "superadmin", true, now, now))
	u, err := repo.GetByID(context.Background(), 1)
	if err != nil || u.Username != "admin01" {
		t.Fatalf("GetByID = (%+v, %v)", u, err)
	}

	mock.ExpectQuery("SELECT id, username, rol").
		WillReturnRows(sqlmock.NewRows([]string{"id", "username", "rol", "activo", "created_at", "last_login_at", "password_hash"}).
			AddRow(1, encUser, "superadmin", true, now, now, "hash123"))
	u2, hash, err := repo.GetByUsername(context.Background(), "admin01")
	if err != nil || u2.Username != "admin01" || hash != "hash123" {
		t.Fatalf("GetByUsername = (%+v, %q, %v)", u2, hash, err)
	}

	mock.ExpectQuery("SELECT EXISTS").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	if exists, err := repo.ExistsByUsername(context.Background(), "admin01"); err != nil || !exists {
		t.Fatalf("ExistsByUsername = (%v, %v)", exists, err)
	}

	mock.ExpectQuery("SELECT COALESCE\\(activo").WillReturnRows(sqlmock.NewRows([]string{"activo"}).AddRow(true))
	if active, err := repo.IsActive(context.Background(), 1); err != nil || !active {
		t.Fatalf("IsActive = (%v, %v)", active, err)
	}

	mock.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	if count, err := repo.CountActiveByRole(context.Background(), "superadmin"); err != nil || count != 2 {
		t.Fatalf("CountActiveByRole = (%d, %v)", count, err)
	}
}

func TestPostgresUserRepository_Mutations(t *testing.T) {
	// Arrange
	db, mock := newMockDB(t)
	cryptoSvc := newTestCrypto(t)
	repo := NewPostgresUserRepository(db, cryptoSvc, 5*time.Second)

	mock.ExpectExec("UPDATE usuarios SET last_login_at").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.UpdateLastLogin(context.Background(), 1); err != nil {
		t.Fatalf("UpdateLastLogin error = %v", err)
	}

	mock.ExpectQuery("INSERT INTO usuarios").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	if id, err := repo.Create(context.Background(), "admin02", "hash", "admin"); err != nil || id != 2 {
		t.Fatalf("Create = (%d, %v)", id, err)
	}

	activo := true
	mock.ExpectExec("UPDATE usuarios").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Update(context.Background(), 2, "admin02", "newhash", "admin", &activo); err != nil {
		t.Fatalf("Update error = %v", err)
	}

	mock.ExpectExec("UPDATE usuarios SET activo").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.SetActive(context.Background(), 2, false); err != nil {
		t.Fatalf("SetActive error = %v", err)
	}

	mock.ExpectExec("DELETE FROM usuarios").WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Delete(context.Background(), 2); err != nil {
		t.Fatalf("Delete error = %v", err)
	}
}
