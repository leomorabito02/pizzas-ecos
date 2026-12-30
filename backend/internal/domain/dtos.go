package domain

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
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

// ---- Sale DTOs ----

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
	VendedorID        *int             `json:"vendedor_id,omitempty"`
	Version           *int             `json:"version,omitempty"`
	Estado            string           `json:"estado"`
	PaymentMethod     string           `json:"payment_method"`
	TipoEntrega       string           `json:"tipo_entrega"`
	Cliente           *string          `json:"cliente,omitempty"`
	TelefonoCliente   *FlexibleInt     `json:"telefono_cliente,omitempty"`
	ProductosEliminar []int            `json:"productos_eliminar,omitempty"`
	Productos         []UpdateSaleItem `json:"productos,omitempty"`
}

// VentaStats represents a sale response hydrated with items and customer info.
type VentaStats struct {
	ID              int           `json:"id"`
	Vendedor        string        `json:"vendedor"`
	Cliente         string        `json:"cliente"`
	TelefonoCliente *int          `json:"telefono_cliente"`
	Total           float64       `json:"total"`
	PaymentMethod   string        `json:"payment_method"`
	Estado          string        `json:"estado"`
	TipoEntrega     string        `json:"tipo_entrega"`
	Version         int           `json:"version"`
	CreatedAt       time.Time     `json:"created_at"`
	Items           []ProductItem `json:"items"`
}

// VendorProductCount represents units sold of a product by a specific vendor.
type VendorProductCount struct {
	Nombre   string `json:"nombre"`
	Cantidad int    `json:"cantidad"`
}

// VendorDebtor represents an unpaid sale entry for a specific vendor.
type VendorDebtor struct {
	VentaID       int     `json:"venta_id"`
	Cliente       string  `json:"cliente"`
	PaymentMethod string  `json:"payment_method"`
	Total         float64 `json:"total"`
}

// VendorSummary aggregates counts, amounts, products, and debtors for a single vendor.
type VendorSummary struct {
	VentasTotales       int                  `json:"ventas_totales"`
	VentasSinPagar      int                  `json:"ventas_sin_pagar"`
	VentasPagadas       int                  `json:"ventas_pagadas"`
	VentasEntregadas    int                  `json:"ventas_entregadas"`
	TotalDelivery       int                  `json:"total_delivery"`
	TotalRetiro         int                  `json:"total_retiro"`
	TotalItems          int                  `json:"total_items"`
	Deuda               float64              `json:"deuda"`
	DeudaEfectivo       float64              `json:"deuda_efectivo"`
	DeudaTransferencia  float64              `json:"deuda_transferencia"`
	Pagado              float64              `json:"pagado"`
	PagadoEfectivo      float64              `json:"pagado_efectivo"`
	PagadoTransferencia float64              `json:"pagado_transferencia"`
	Total                float64              `json:"total"`
	ProductosVendidos    []VendorProductCount `json:"productos_vendidos"`
	ProductosDesglosados []VendorProductCount `json:"productos_desglosados"`
	Deudores             []VendorDebtor       `json:"deudores"`
}

// VendorDashboardResponse holds scoped metrics, sales, and customers for a single vendor.
type VendorDashboardResponse struct {
	Vendedor Vendedor      `json:"vendedor"`
	Resumen  VendorSummary `json:"resumen"`
	Ventas   []VentaStats  `json:"ventas"`
	Clientes []Cliente     `json:"clientes"`
}

// DeliveriesSummary aggregates quick operational counters for the deliveries screen.
type DeliveriesSummary struct {
	Total               int `json:"total"`
	PendientesEntrega   int `json:"pendientes_entrega"`
	SinPagar            int `json:"sin_pagar"`
	PagadasPorEntregar  int `json:"pagadas_por_entregar"`
	Entregadas          int `json:"entregadas"`
}

// DeliveriesResponse returns filtered sales and live operational counts for deliveries.
type DeliveriesResponse struct {
	Resumen DeliveriesSummary `json:"resumen"`
	Ventas  []VentaStats      `json:"ventas"`
}

// DataResponse holds initial bootstrap data for the sales form.
type DataResponse struct {
	ClientesPorVendedor map[string][]Cliente `json:"clientesPorVendedor"`
	Vendedores          []Vendedor           `json:"vendedores"`
	Productos           []Producto           `json:"productos"`
	Config              EventConfig          `json:"config"`
}

// UpdateEventConfigRequest represents partial or full payload to update event settings and feature toggles.
type UpdateEventConfigRequest struct {
	FechaEntrega            *string `json:"fecha_entrega,omitempty"`
	LugarRetiro             *string `json:"lugar_retiro,omitempty"`
	VentasHabilitadas       *bool   `json:"ventas_habilitadas,omitempty"`
	EdicionVentasHabilitada *bool   `json:"edicion_ventas_habilitada,omitempty"`
	DonacionesHabilitadas   *bool   `json:"donaciones_habilitadas,omitempty"`
	MensajeCierre           *string `json:"mensaje_cierre,omitempty"`
}

// ---- Donation DTOs ----

// CreateDonationRequest represents payload to register a donation (no vendor or products).
type CreateDonationRequest struct {
	Nombre        string      `json:"nombre,omitempty"`
	Telefono      FlexibleInt `json:"telefono,omitempty"`
	Monto         float64     `json:"monto"`
	PaymentMethod string      `json:"payment_method"`
}

// ---- Auth & User DTOs ----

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
	Activo   *bool  `json:"activo,omitempty"`
}

// SetUserStatusRequest represents payload to activate or deactivate a user account.
type SetUserStatusRequest struct {
	Activo bool `json:"activo"`
}

// AuditLogFilter holds query parameters for filtering and paginating audit logs.
type AuditLogFilter struct {
	UsuarioID int
	Accion    string
	Entidad   string
	Limit     int
	Offset    int
}

// ---- Vendor & Product DTOs ----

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
