package validator

import (
	"fmt"
	"strings"
	"unicode"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/sanitizer"
)

const (
	MaxItemsPerSale    = 50
	MaxQuantityPerItem = 100
	MaxProductPrice    = 1000000.0
	MaxPaginationLimit = 100
	DefaultPageLimit   = 10
	MaxPasswordBytes   = 72
)

var (
	allowedPaymentMethods = map[string]bool{
		"efectivo":      true,
		"tarjeta":       true,
		"transferencia": true,
		"qr":            true,
	}
	allowedUpdatePayments = map[string]bool{
		"efectivo":      true,
		"transferencia": true,
		"tarjeta":       true,
		"qr":            true,
	}
	allowedSaleStates = map[string]bool{
		"sin_pagar": true,
		"pagada":    true,
		"entregada": true,
		"cancelada": true,
	}
	allowedDeliveryTypes = map[string]bool{
		"retiro":   true,
		"envio":    true,
		"delivery": true,
	}
	allowedRoles = map[string]bool{
		"superadmin": true,
		"admin":      true,
		"vendedor":   true,
	}
	allowedAdminRoles = map[string]bool{
		"superadmin": true,
		"admin":      true,
	}
)

// ValidationError represents a single field-level validation failure.
type ValidationError struct {
	Field   string
	Message string
}

// Result collects validation errors across all fields of a request.
type Result struct {
	Errors []ValidationError
}

// Add appends a field validation error.
func (r *Result) Add(field, message string) {
	r.Errors = append(r.Errors, ValidationError{Field: field, Message: message})
}

// IsValid returns true when no validation errors were recorded.
func (r *Result) IsValid() bool {
	return len(r.Errors) == 0
}

// Message returns a concatenated error string suitable for API responses.
func (r *Result) Message() string {
	if len(r.Errors) == 0 {
		return ""
	}
	parts := make([]string, len(r.Errors))
	for i, e := range r.Errors {
		parts[i] = fmt.Sprintf("%s: %s", e.Field, e.Message)
	}
	return strings.Join(parts, "; ")
}

const (
	errRequestRequired      = "solicitud requerida"
	errInvalidPaymentMethod = "método de pago inválido"
	errQuantityRangeFmt     = "cantidad debe estar entre 1 y %d"
	errUsernameRequired     = "usuario requerido"
	errPasswordTooLong      = "contraseña excede el tamaño máximo permitido"
)

func validateCreateSaleItems(items []domain.ProductItem, res *Result) {
	if len(items) == 0 {
		res.Add("items", "al menos un producto es requerido")
		return
	}
	if len(items) > MaxItemsPerSale {
		res.Add("items", fmt.Sprintf("demasiados items (máximo %d)", MaxItemsPerSale))
		return
	}
	for i := range items {
		items[i].Tipo = sanitizer.Enum(items[i].Tipo)
		if items[i].ProductID <= 0 {
			res.Add(fmt.Sprintf("items[%d].product_id", i), "ID de producto inválido")
		}
		if items[i].Cantidad <= 0 || items[i].Cantidad > MaxQuantityPerItem {
			res.Add(fmt.Sprintf("items[%d].cantidad", i), fmt.Sprintf(errQuantityRangeFmt, MaxQuantityPerItem))
		}
		if items[i].Precio < 0 {
			res.Add(fmt.Sprintf("items[%d].precio", i), "precio no puede ser negativo")
		}
	}
}

func validatePersonLength(value, field, label string, res *Result) {
	if value == "" {
		res.Add(field, label+" es requerido")
	} else if len([]rune(value)) < 2 || len([]rune(value)) > 100 {
		res.Add(field, "nombre de "+label+" debe tener entre 2 y 100 caracteres")
	}
}

// SanitizeAndValidateCreateSale normalizes and validates a sale creation payload.
func SanitizeAndValidateCreateSale(req *domain.CreateSaleRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Vendedor = sanitizer.Text(req.Vendedor)
	req.Cliente = sanitizer.Text(req.Cliente)
	req.PaymentMethod = sanitizer.Enum(req.PaymentMethod)
	req.Estado = sanitizer.Enum(req.Estado)
	req.TipoEntrega = sanitizer.Enum(req.TipoEntrega)

	validatePersonLength(req.Vendedor, "vendedor", "vendedor", res)
	validatePersonLength(req.Cliente, "cliente", "cliente", res)
	validatePhone(int(req.TelefonoCliente), "telefono_cliente", res)
	validateCreateSaleItems(req.Items, res)

	if !allowedPaymentMethods[req.PaymentMethod] {
		res.Add("payment_method", errInvalidPaymentMethod)
	}

	if req.Estado == "" {
		req.Estado = "sin_pagar"
	} else if !allowedSaleStates[req.Estado] {
		res.Add("estado", "estado inválido")
	}

	if req.TipoEntrega == "" {
		req.TipoEntrega = "retiro"
	} else if !allowedDeliveryTypes[req.TipoEntrega] {
		res.Add("tipo_entrega", "tipo de entrega inválido")
	}

	return res
}

func validateUpdateSaleCustomer(req *domain.UpdateSaleRequest, res *Result) {
	if req.Cliente != nil {
		cleaned := sanitizer.Text(*req.Cliente)
		*req.Cliente = cleaned
		if cleaned == "" {
			res.Add("cliente", "el cliente no puede estar vacío")
		} else if len([]rune(cleaned)) < 2 || len([]rune(cleaned)) > 100 {
			res.Add("cliente", "nombre de cliente debe tener entre 2 y 100 caracteres")
		} else if !isValidPersonName(cleaned) {
			res.Add("cliente", "nombre de cliente contiene caracteres inválidos")
		}
	}
	if req.TelefonoCliente != nil {
		validatePhone(int(*req.TelefonoCliente), "telefono_cliente", res)
	}
}

func validateUpdateSaleItems(req *domain.UpdateSaleRequest, res *Result) {
	if len(req.Productos) > MaxItemsPerSale {
		res.Add("productos", fmt.Sprintf("demasiados productos (máximo %d)", MaxItemsPerSale))
	}
	if len(req.ProductosEliminar) > MaxItemsPerSale {
		res.Add("productos_eliminar", fmt.Sprintf("demasiados productos a eliminar (máximo %d)", MaxItemsPerSale))
	}
	for i, item := range req.Productos {
		if item.ProductoID <= 0 {
			res.Add(fmt.Sprintf("productos[%d].producto_id", i), "ID de producto inválido")
		}
		if item.Cantidad <= 0 || item.Cantidad > MaxQuantityPerItem {
			res.Add(fmt.Sprintf("productos[%d].cantidad", i), fmt.Sprintf(errQuantityRangeFmt, MaxQuantityPerItem))
		}
		if item.DetalleID != nil && *item.DetalleID <= 0 {
			res.Add(fmt.Sprintf("productos[%d].detalle_id", i), "detalle_id inválido")
		}
	}
	for i, delID := range req.ProductosEliminar {
		if delID <= 0 {
			res.Add(fmt.Sprintf("productos_eliminar[%d]", i), "ID de detalle inválido")
		}
	}
}

// SanitizeAndValidateUpdateSale normalizes and validates a typed sale update payload.
func SanitizeAndValidateUpdateSale(req *domain.UpdateSaleRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Estado = sanitizer.Enum(req.Estado)
	req.PaymentMethod = sanitizer.Enum(req.PaymentMethod)
	req.TipoEntrega = sanitizer.Enum(req.TipoEntrega)

	if !allowedSaleStates[req.Estado] {
		res.Add("estado", "estado inválido")
	}
	if req.VendedorID != nil && *req.VendedorID <= 0 {
		res.Add("vendedor_id", "ID de vendedor inválido")
	}
	if req.Version != nil && *req.Version <= 0 {
		res.Add("version", "versión de venta inválida")
	}
	if !allowedUpdatePayments[req.PaymentMethod] {
		res.Add("payment_method", errInvalidPaymentMethod)
	}
	if req.TipoEntrega != "" && !allowedDeliveryTypes[req.TipoEntrega] {
		res.Add("tipo_entrega", "tipo de entrega inválido")
	}

	validateUpdateSaleCustomer(req, res)
	validateUpdateSaleItems(req, res)

	return res
}

// SanitizeAndValidateCreateProduct normalizes and validates a product creation payload.
func SanitizeAndValidateCreateProduct(req *domain.CreateProductRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.TipoPizza = sanitizer.Text(req.TipoPizza)
	req.Descripcion = sanitizer.Text(req.Descripcion)

	validateProductFields(req.TipoPizza, req.Descripcion, req.Precio, req.EsCombo, req.Componentes, 0, res)
	return res
}

// SanitizeAndValidateUpdateProduct normalizes and validates a product update payload.
func SanitizeAndValidateUpdateProduct(productID int, req *domain.UpdateProductRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.TipoPizza = sanitizer.Text(req.TipoPizza)
	req.Descripcion = sanitizer.Text(req.Descripcion)

	validateProductFields(req.TipoPizza, req.Descripcion, req.Precio, req.EsCombo, req.Componentes, productID, res)
	return res
}

func validateComboComponents(components []domain.ComboProducto, selfID int, res *Result) {
	if len(components) == 0 {
		res.Add("componentes", "un combo debe tener al menos un componente")
	}
	for i, c := range components {
		if c.ProductoID <= 0 {
			res.Add(fmt.Sprintf("componentes[%d].producto_id", i), "producto_id inválido")
		}
		if selfID > 0 && c.ProductoID == selfID {
			res.Add(fmt.Sprintf("componentes[%d].producto_id", i), "un combo no puede referenciarse a sí mismo")
		}
		if c.Cantidad <= 0 || c.Cantidad > MaxQuantityPerItem {
			res.Add(fmt.Sprintf("componentes[%d].cantidad", i), fmt.Sprintf(errQuantityRangeFmt, MaxQuantityPerItem))
		}
	}
}

func validateProductFields(name, desc string, price float64, isCombo bool, components []domain.ComboProducto, selfID int, res *Result) {
	if name == "" {
		res.Add("tipo_pizza", "nombre del producto es requerido")
	} else if len([]rune(name)) < 2 || len([]rune(name)) > 50 {
		res.Add("tipo_pizza", "nombre del producto debe tener entre 2 y 50 caracteres")
	}

	if len([]rune(desc)) > 200 {
		res.Add("descripcion", "descripción demasiado larga (máximo 200 caracteres)")
	}

	if price <= 0 || price > MaxProductPrice {
		res.Add("precio", fmt.Sprintf("precio debe estar entre 0.01 y %.0f", MaxProductPrice))
	}

	if isCombo {
		validateComboComponents(components, selfID, res)
	}
}

// SanitizeAndValidateVendor normalizes and validates a vendor request payload.
func SanitizeAndValidateVendor(req *domain.VendorRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Nombre = sanitizer.Text(req.Nombre)
	if req.Nombre == "" {
		res.Add("nombre", "nombre es requerido")
	} else if len([]rune(req.Nombre)) < 2 || len([]rune(req.Nombre)) > 100 {
		res.Add("nombre", "nombre debe tener entre 2 y 100 caracteres")
	} else if !isValidPersonName(req.Nombre) {
		res.Add("nombre", "nombre contiene caracteres inválidos")
	}

	return res
}

// SanitizeAndValidateLogin normalizes and validates login credentials.
func SanitizeAndValidateLogin(req *domain.LoginRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Username = sanitizer.Username(req.Username)
	if req.Username == "" {
		res.Add("username", errUsernameRequired)
	} else if len([]rune(req.Username)) > 100 {
		res.Add("username", "usuario demasiado largo")
	}

	if req.Password == "" {
		res.Add("password", "contraseña requerida")
	} else if len(req.Password) < 4 {
		res.Add("password", "contraseña debe tener al menos 4 caracteres")
	} else if len([]byte(req.Password)) > MaxPasswordBytes {
		res.Add("password", errPasswordTooLong)
	}

	return res
}

func validateManagedUsername(username string, res *Result) {
	if username == "" {
		res.Add("username", errUsernameRequired)
	} else if len([]rune(username)) < 3 || len([]rune(username)) > 100 {
		res.Add("username", "usuario debe tener entre 3 y 100 caracteres")
	} else if strings.ContainsAny(username, " \t\n\r") {
		res.Add("username", "usuario no puede contener espacios")
	}
}

// SanitizeAndValidateCreateUser normalizes and validates new user creation payload.
func SanitizeAndValidateCreateUser(req *domain.CreateUserRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Username = sanitizer.Username(req.Username)
	req.Rol = sanitizer.Enum(req.Rol)
	if req.Rol == "" {
		req.Rol = "admin"
	}

	validateManagedUsername(req.Username, res)

	if !allowedAdminRoles[req.Rol] {
		res.Add("rol", "rol debe ser 'admin' o 'superadmin'")
	}

	if req.Password == "" {
		res.Add("password", "contraseña requerida")
	} else if len(req.Password) < 8 {
		res.Add("password", "contraseña debe tener al menos 8 caracteres")
	} else if len([]byte(req.Password)) > MaxPasswordBytes {
		res.Add("password", errPasswordTooLong)
	}

	return res
}

// SanitizeAndValidateUpdateUser normalizes and validates user update payload.
func SanitizeAndValidateUpdateUser(req *domain.UpdateUserRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Username = sanitizer.Username(req.Username)
	req.Rol = sanitizer.Enum(req.Rol)

	validateManagedUsername(req.Username, res)

	if !allowedRoles[req.Rol] {
		res.Add("rol", "rol debe ser 'superadmin', 'admin' o 'vendedor'")
	}

	if req.Password != "" {
		if len(req.Password) < 8 {
			res.Add("password", "contraseña debe tener al menos 8 caracteres")
		} else if len([]byte(req.Password)) > MaxPasswordBytes {
			res.Add("password", errPasswordTooLong)
		}
	}

	return res
}

// SanitizeAndValidateEventConfig normalizes and validates event settings and operational toggles.
func SanitizeAndValidateEventConfig(req *domain.UpdateEventConfigRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	if req.FechaEntrega != nil {
		cleaned := sanitizer.Text(*req.FechaEntrega)
		*req.FechaEntrega = cleaned
		if len([]rune(cleaned)) > 100 {
			res.Add("fecha_entrega", "fecha de entrega demasiado larga (máximo 100 caracteres)")
		}
	}
	if req.LugarRetiro != nil {
		cleaned := sanitizer.Text(*req.LugarRetiro)
		*req.LugarRetiro = cleaned
		if len([]rune(cleaned)) > 200 {
			res.Add("lugar_retiro", "lugar de retiro demasiado largo (máximo 200 caracteres)")
		}
	}
	if req.MensajeCierre != nil {
		cleaned := sanitizer.Text(*req.MensajeCierre)
		*req.MensajeCierre = cleaned
		if len([]rune(cleaned)) > 250 {
			res.Add("mensaje_cierre", "mensaje de cierre demasiado largo (máximo 250 caracteres)")
		}
	}

	return res
}

const MaxDonationAmount = 10000000.0

// SanitizeAndValidateCreateDonation normalizes and validates a donation creation payload.
func SanitizeAndValidateCreateDonation(req *domain.CreateDonationRequest) *Result {
	res := &Result{}
	if req == nil {
		res.Add("request", errRequestRequired)
		return res
	}

	req.Nombre = sanitizer.Text(req.Nombre)
	req.PaymentMethod = sanitizer.Enum(req.PaymentMethod)

	if len([]rune(req.Nombre)) > 100 {
		res.Add("nombre", "nombre del donante demasiado largo (máximo 100 caracteres)")
	} else if req.Nombre != "" && !isValidPersonName(req.Nombre) {
		res.Add("nombre", "nombre del donante contiene caracteres inválidos")
	}

	validatePhone(int(req.Telefono), "telefono", res)

	if req.Monto <= 0 || req.Monto > MaxDonationAmount {
		res.Add("monto", fmt.Sprintf("monto debe estar entre 0.01 y %.0f", MaxDonationAmount))
	}

	if !allowedPaymentMethods[req.PaymentMethod] {
		res.Add("payment_method", errInvalidPaymentMethod)
	}

	return res
}

// SanitizeSearchQuery trims, strips HTML/control chars, and caps free-text search terms.
func SanitizeSearchQuery(raw string, maxRunes int) string {
	clean := sanitizer.Text(raw)
	runes := []rune(clean)
	if maxRunes > 0 && len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return clean
}

// ClampPagination bounds limit and page into safe ranges to prevent excessive query scans.
func ClampPagination(limit, page int) (int, int) {
	if limit <= 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPaginationLimit {
		limit = MaxPaginationLimit
	}
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * limit
	return limit, offset
}

func validatePhone(tel int, field string, res *Result) {
	if tel == 0 {
		return
	}
	if tel < 10 || tel > 999999999999999 {
		res.Add(field, "teléfono debe tener entre 2 y 15 dígitos")
	}
}

func isValidPersonName(name string) bool {
	for _, r := range name {
		if unicode.IsLetter(r) || r == ' ' || r == '\'' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}
