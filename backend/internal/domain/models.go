package domain

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

// FlexibleInt unmarshals JSON integer, float, empty string, null, or numeric string into int.
type FlexibleInt int

// UnmarshalJSON parses a numeric JSON value or numeric string into FlexibleInt.
func (f *FlexibleInt) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" || trimmed == `""` {
		*f = 0
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) && strings.HasSuffix(trimmed, `"`) {
		unquoted, err := strconv.Unquote(trimmed)
		if err != nil {
			return fmt.Errorf("invalid string number: %w", err)
		}
		unquoted = strings.TrimSpace(unquoted)
		if unquoted == "" {
			*f = 0
			return nil
		}
		n, err := strconv.Atoi(unquoted)
		if err != nil {
			return fmt.Errorf("invalid integer value: %w", err)
		}
		*f = FlexibleInt(n)
		return nil
	}
	var floatVal float64
	if err := json.Unmarshal(data, &floatVal); err != nil {
		return fmt.Errorf("invalid numeric value: %w", err)
	}
	*f = FlexibleInt(int(floatVal))
	return nil
}

// ProductItem represents an individual line item within a sale.
type ProductItem struct {
	DetalleID int     `json:"detalle_id"`
	Tipo      string  `json:"tipo"`
	ProductID int     `json:"product_id"`
	Cantidad  int     `json:"cantidad"`
	Precio    float64 `json:"precio"`
	Total     float64 `json:"total"`
}

// CreateSaleRequest represents the payload to create a new sale.
type CreateSaleRequest struct {
	Vendedor        string        `json:"vendedor"`
	Cliente         string        `json:"cliente"`
	Items           []ProductItem `json:"items"`
	PaymentMethod   string        `json:"payment_method"`
	Estado          string        `json:"estado"`
	TipoEntrega     string        `json:"tipo_entrega"`
	TelefonoCliente FlexibleInt   `json:"telefono_cliente"`
}

// UpdateSaleItem represents a product line item to insert or update in an existing sale.
type UpdateSaleItem struct {
	DetalleID  *int `json:"detalle_id"`
	ProductoID int  `json:"producto_id"`
	Cantidad   int  `json:"cantidad"`
}

// UpdateSaleRequest represents the strictly typed payload to update an existing sale.
type UpdateSaleRequest struct {
	Estado            string           `json:"estado"`
	PaymentMethod     string           `json:"payment_method"`
	TipoEntrega       string           `json:"tipo_entrega"`
	Cliente           *string          `json:"cliente,omitempty"`
	TelefonoCliente   *FlexibleInt     `json:"telefono_cliente,omitempty"`
	ProductosEliminar []int            `json:"productos_eliminar,omitempty"`
	Productos         []UpdateSaleItem `json:"productos,omitempty"`
}

// DataResponse holds initial bootstrap data for the sales form.
type DataResponse struct {
	ClientesPorVendedor map[string][]Cliente `json:"clientesPorVendedor"`
	Vendedores          []Vendedor           `json:"vendedores"`
	Productos           []Producto           `json:"productos"`
}

// VentaStats represents a sale with hydrated items and customer info.
type VentaStats struct {
	ID              int           `json:"id"`
	Vendedor        string        `json:"vendedor"`
	Cliente         string        `json:"cliente"`
	TelefonoCliente *int          `json:"telefono_cliente"`
	Total           float64       `json:"total"`
	PaymentMethod   string        `json:"payment_method"`
	Estado          string        `json:"estado"`
	TipoEntrega     string        `json:"tipo_entrega"`
	CreatedAt       time.Time     `json:"created_at"`
	Items           []ProductItem `json:"items"`
}

// Cliente represents a customer with optional phone number.
type Cliente struct {
	ID       int    `json:"id"`
	Nombre   string `json:"nombre"`
	Telefono int    `json:"telefono"`
}

// LoginRequest represents credentials for authentication.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse represents the authenticated session response.
type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// User represents a system user without password material.
type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
}

// TokenClaims represents JWT payload claims.
type TokenClaims struct {
	UserID   int    `json:"user_id,omitempty"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
	jwt.RegisteredClaims
}

// CreateUserRequest represents payload to create an admin user.
type CreateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Rol      string `json:"rol,omitempty"`
}

// UpdateUserRequest represents payload to update an existing user.
type UpdateUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Rol      string `json:"rol"`
}

// ComboProducto represents a component inside a combo product.
type ComboProducto struct {
	ComboID    int `json:"combo_id,omitempty"`
	ProductoID int `json:"producto_id"`
	Cantidad   int `json:"cantidad"`
}

// Producto represents a catalog product or combo.
type Producto struct {
	ID          int             `json:"id"`
	TipoPizza   string          `json:"tipo_pizza"`
	Descripcion string          `json:"descripcion"`
	Precio      float64         `json:"precio"`
	Activo      bool            `json:"activo"`
	EsCombo     bool            `json:"es_combo"`
	Componentes []ComboProducto `json:"componentes,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Vendedor represents a sales vendor.
type Vendedor struct {
	ID     int    `json:"id"`
	Nombre string `json:"nombre"`
}

// VendorRequest represents payload to create or update a vendor.
type VendorRequest struct {
	Nombre string `json:"nombre"`
}

// CreateProductRequest represents payload to create a product or combo.
type CreateProductRequest struct {
	TipoPizza   string          `json:"tipo_pizza"`
	Descripcion string          `json:"descripcion"`
	Precio      float64         `json:"precio"`
	EsCombo     bool            `json:"es_combo"`
	Componentes []ComboProducto `json:"componentes"`
}

// UpdateProductRequest represents payload to update a product or combo.
type UpdateProductRequest struct {
	TipoPizza   string          `json:"tipo_pizza"`
	Precio      float64         `json:"precio"`
	Descripcion string          `json:"descripcion"`
	Activo      bool            `json:"activo"`
	EsCombo     bool            `json:"es_combo"`
	Componentes []ComboProducto `json:"componentes"`
}
