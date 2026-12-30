package validator

import (
	"testing"

	"pizzas-ecos/internal/domain"
)

func TestSanitizeAndValidateCreateSale(t *testing.T) {
	// Arrange
	req := &domain.CreateSaleRequest{
		Vendedor:        "  <b>Juan Pérez</b> ",
		Cliente:         "  María\x00 García ",
		TelefonoCliente: 1123456789,
		Items: []domain.ProductItem{
			{ProductID: 1, Cantidad: 2, Precio: 100},
		},
		PaymentMethod: " EFECTIVO ",
		Estado:        "",
		TipoEntrega:   " DELIVERY ",
	}

	// Act
	res := SanitizeAndValidateCreateSale(req)

	// Assert
	if !res.IsValid() {
		t.Fatalf("expected valid sale, got errors: %s", res.Message())
	}
	if req.Vendedor != "Juan Pérez" {
		t.Errorf("Vendedor = %q, want Juan Pérez", req.Vendedor)
	}
	if req.Cliente != "María García" {
		t.Errorf("Cliente = %q, want María García", req.Cliente)
	}
	if req.PaymentMethod != "efectivo" || req.Estado != "sin_pagar" || req.TipoEntrega != "delivery" {
		t.Errorf("unexpected normalized enums: %+v", req)
	}
}

func TestSanitizeAndValidateCreateSale_RejectsInvalidInputs(t *testing.T) {
	// Arrange
	req := &domain.CreateSaleRequest{
		Vendedor:        "",
		Cliente:         "A",
		TelefonoCliente: 5,
		Items:           []domain.ProductItem{},
		PaymentMethod:   "bitcoin",
		Estado:          "hacked",
		TipoEntrega:     "drone",
	}

	// Act
	res := SanitizeAndValidateCreateSale(req)

	// Assert
	if res.IsValid() {
		t.Fatal("expected validation failure")
	}
	if len(res.Errors) < 6 {
		t.Errorf("expected multiple validation errors, got %d: %s", len(res.Errors), res.Message())
	}
}

func TestSanitizeAndValidateUpdateProduct_RejectsSelfCombo(t *testing.T) {
	// Arrange
	req := &domain.UpdateProductRequest{
		TipoPizza: "Combo Loco",
		Precio:    5000,
		EsCombo:   true,
		Componentes: []domain.ComboProducto{
			{ProductoID: 42, Cantidad: 1},
		},
	}

	// Act
	res := SanitizeAndValidateUpdateProduct(42, req)

	// Assert
	if res.IsValid() {
		t.Fatal("expected error when combo references itself")
	}
}

func TestClampPagination(t *testing.T) {
	// Arrange & Act
	limit, offset := ClampPagination(99999, -5)

	// Assert
	if limit != MaxPaginationLimit {
		t.Errorf("limit = %d, want %d", limit, MaxPaginationLimit)
	}
	if offset != 0 {
		t.Errorf("offset = %d, want 0", offset)
	}
}

func TestSanitizeAndValidateEventConfig(t *testing.T) {
	// Arrange
	fecha := " 2026-07-18 "
	lugar := " <b>Parroquia San Juan</b> "
	msg := "  <em>La carga cerró</em>  "
	req := &domain.UpdateEventConfigRequest{
		FechaEntrega:  &fecha,
		LugarRetiro:   &lugar,
		MensajeCierre: &msg,
	}

	// Act
	res := SanitizeAndValidateEventConfig(req)

	// Assert
	if !res.IsValid() {
		t.Fatalf("expected valid config, got %s", res.Message())
	}
	if *req.FechaEntrega != "2026-07-18" || *req.LugarRetiro != "Parroquia San Juan" || *req.MensajeCierre != "La carga cerró" {
		t.Errorf("unexpected sanitized config: fecha=%q lugar=%q msg=%q", *req.FechaEntrega, *req.LugarRetiro, *req.MensajeCierre)
	}

	// Arrange: MensajeCierre exceeding 250 characters must fail
	longMsg := string(make([]byte, 251))
	for i := range longMsg {
		_ = i
	}
	tooLong := ""
	for i := 0; i < 251; i++ {
		tooLong += "a"
	}
	invalidReq := &domain.UpdateEventConfigRequest{MensajeCierre: &tooLong}

	// Act
	invalidRes := SanitizeAndValidateEventConfig(invalidReq)

	// Assert
	if invalidRes.IsValid() {
		t.Fatal("expected validation error when mensaje_cierre exceeds 250 characters")
	}
}

func TestSanitizeAndValidateCreateDonation(t *testing.T) {
	// Arrange: anonymous valid donation
	anon := &domain.CreateDonationRequest{
		Monto:         2500.50,
		PaymentMethod: " TRANSFERENCIA ",
	}

	// Act
	resAnon := SanitizeAndValidateCreateDonation(anon)

	// Assert
	if !resAnon.IsValid() {
		t.Fatalf("expected valid anonymous donation, got: %s", resAnon.Message())
	}
	if anon.PaymentMethod != "transferencia" {
		t.Errorf("PaymentMethod = %q, want transferencia", anon.PaymentMethod)
	}

	// Arrange: named donation with HTML tags and phone
	named := &domain.CreateDonationRequest{
		Nombre:        "  <b>Laura Gómez</b> ",
		Telefono:      domain.FlexibleInt(1155554444),
		Monto:         5000,
		PaymentMethod: "efectivo",
	}

	// Act
	resNamed := SanitizeAndValidateCreateDonation(named)

	// Assert
	if !resNamed.IsValid() {
		t.Fatalf("expected valid named donation, got: %s", resNamed.Message())
	}
	if named.Nombre != "Laura Gómez" {
		t.Errorf("Nombre = %q, want Laura Gómez", named.Nombre)
	}

	// Arrange: invalid donation (amount <= 0, invalid payment method, bad phone)
	invalid := &domain.CreateDonationRequest{
		Telefono:      domain.FlexibleInt(5),
		Monto:         0,
		PaymentMethod: "crypto",
	}

	// Act
	resInvalid := SanitizeAndValidateCreateDonation(invalid)

	// Assert
	if resInvalid.IsValid() || len(resInvalid.Errors) < 3 {
		t.Errorf("expected >=3 validation errors, got %d (%s)", len(resInvalid.Errors), resInvalid.Message())
	}
}

func TestSanitizeAndValidateCreateUser_Enforces8CharPasswordAndRoles(t *testing.T) {
	// Arrange: valid superadmin with 8+ char password
	valid := &domain.CreateUserRequest{
		Username: "leo_admin",
		Password: "Password123!",
		Rol:      "SUPERADMIN",
	}
	if res := SanitizeAndValidateCreateUser(valid); !res.IsValid() || valid.Rol != "superadmin" {
		t.Fatalf("expected valid superadmin, got %s (rol=%s)", res.Message(), valid.Rol)
	}

	// Arrange: weak password (<8 chars) & invalid role
	invalid := &domain.CreateUserRequest{
		Username: "usr",
		Password: "1234",
		Rol:      "owner",
	}
	res := SanitizeAndValidateCreateUser(invalid)
	if res.IsValid() || len(res.Errors) < 2 {
		t.Errorf("expected password + role validation errors, got %d (%s)", len(res.Errors), res.Message())
	}
}

func TestSanitizeAndValidateUpdateSale(t *testing.T) {
	// Arrange: nil request
	if res := SanitizeAndValidateUpdateSale(nil); res.IsValid() {
		t.Fatal("expected error for nil UpdateSaleRequest")
	}

	// Arrange: valid update request
	vendorID := 5
	version := 2
	cliente := "  <b>Carlos López</b> "
	phone := domain.FlexibleInt(1144445555)
	detID := 10
	req := &domain.UpdateSaleRequest{
		Estado:            " PAGADA ",
		PaymentMethod:     " TRANSFERENCIA ",
		TipoEntrega:       " RETIRO ",
		VendedorID:        &vendorID,
		Version:           &version,
		Cliente:           &cliente,
		TelefonoCliente:   &phone,
		Productos:         []domain.UpdateSaleItem{{DetalleID: &detID, ProductoID: 1, Cantidad: 3}},
		ProductosEliminar: []int{7},
	}

	// Act
	res := SanitizeAndValidateUpdateSale(req)

	// Assert
	if !res.IsValid() {
		t.Fatalf("expected valid update sale, got %s", res.Message())
	}
	if *req.Cliente != "Carlos López" || req.Estado != "pagada" || req.PaymentMethod != "transferencia" || req.TipoEntrega != "retiro" {
		t.Errorf("unexpected sanitized update sale: %+v", req)
	}

	// Arrange: invalid fields
	badVendor := 0
	badVer := -1
	badCliente := "A"
	badDet := 0
	badPhone := domain.FlexibleInt(3)
	badReq := &domain.UpdateSaleRequest{
		Estado:            "unknown",
		PaymentMethod:     "crypto",
		TipoEntrega:       "teleport",
		VendedorID:        &badVendor,
		Version:           &badVer,
		Cliente:           &badCliente,
		TelefonoCliente:   &badPhone,
		Productos:         []domain.UpdateSaleItem{{DetalleID: &badDet, ProductoID: 0, Cantidad: 0}},
		ProductosEliminar: []int{0},
	}

	// Act
	badRes := SanitizeAndValidateUpdateSale(badReq)

	// Assert
	if badRes.IsValid() || len(badRes.Errors) < 8 {
		t.Errorf("expected >=8 errors, got %d (%s)", len(badRes.Errors), badRes.Message())
	}
}

func TestSanitizeAndValidateCreateProduct(t *testing.T) {
	// Arrange: nil
	if res := SanitizeAndValidateCreateProduct(nil); res.IsValid() {
		t.Fatal("expected error for nil CreateProductRequest")
	}

	// Arrange: valid product
	valid := &domain.CreateProductRequest{
		TipoPizza:   "  <b>Muzzarella</b> ",
		Descripcion: "  Clásica  ",
		Precio:      6500,
	}

	// Act
	res := SanitizeAndValidateCreateProduct(valid)

	// Assert
	if !res.IsValid() || valid.TipoPizza != "Muzzarella" || valid.Descripcion != "Clásica" {
		t.Fatalf("expected valid product, got %s (%+v)", res.Message(), valid)
	}

	// Arrange: invalid combo without components
	bad := &domain.CreateProductRequest{
		TipoPizza: "X",
		Precio:    0,
		EsCombo:   true,
	}
	if badRes := SanitizeAndValidateCreateProduct(bad); badRes.IsValid() || len(badRes.Errors) < 3 {
		t.Errorf("expected >=3 errors, got %d (%s)", len(badRes.Errors), badRes.Message())
	}
}

func TestSanitizeAndValidateVendor(t *testing.T) {
	if SanitizeAndValidateVendor(nil).IsValid() {
		t.Fatal("expected error for nil VendorRequest")
	}
	valid := &domain.VendorRequest{Nombre: "  Ana Pérez  "}
	if res := SanitizeAndValidateVendor(valid); !res.IsValid() || valid.Nombre != "Ana Pérez" {
		t.Fatalf("expected valid vendor, got %s", res.Message())
	}
	invalid := &domain.VendorRequest{Nombre: "Juan123!"}
	if SanitizeAndValidateVendor(invalid).IsValid() {
		t.Fatal("expected error for invalid vendor characters")
	}
}

func TestSanitizeAndValidateLogin(t *testing.T) {
	if SanitizeAndValidateLogin(nil).IsValid() {
		t.Fatal("expected error for nil LoginRequest")
	}
	valid := &domain.LoginRequest{Username: "  AdminUser ", Password: "secret"}
	if res := SanitizeAndValidateLogin(valid); !res.IsValid() || valid.Username != "AdminUser" {
		t.Fatalf("expected valid login, got %s (user=%q)", res.Message(), valid.Username)
	}
	bad := &domain.LoginRequest{Username: "", Password: "12"}
	if res := SanitizeAndValidateLogin(bad); res.IsValid() || len(res.Errors) < 2 {
		t.Errorf("expected >=2 errors, got %d (%s)", len(res.Errors), res.Message())
	}
}

func TestSanitizeAndValidateUpdateUser(t *testing.T) {
	if SanitizeAndValidateUpdateUser(nil).IsValid() {
		t.Fatal("expected error for nil UpdateUserRequest")
	}
	valid := &domain.UpdateUserRequest{Username: "  editor_01 ", Rol: "ADMIN"}
	if res := SanitizeAndValidateUpdateUser(valid); !res.IsValid() || valid.Rol != "admin" {
		t.Fatalf("expected valid user update, got %s", res.Message())
	}
	bad := &domain.UpdateUserRequest{Username: "a b", Rol: "invalid", Password: "123"}
	if res := SanitizeAndValidateUpdateUser(bad); res.IsValid() || len(res.Errors) < 3 {
		t.Errorf("expected >=3 errors, got %d (%s)", len(res.Errors), res.Message())
	}
}

func TestSanitizeSearchQuery(t *testing.T) {
	// Arrange & Act
	got := SanitizeSearchQuery("  <b>María García</b>  ", 5)

	// Assert
	if got != "María" {
		t.Errorf("SanitizeSearchQuery() = %q, want María", got)
	}
	if empty := SanitizeSearchQuery("", 20); empty != "" {
		t.Errorf("expected empty string, got %q", empty)
	}
}
