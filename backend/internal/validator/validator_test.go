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
