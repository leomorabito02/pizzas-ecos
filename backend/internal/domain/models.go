package domain

import (
	"time"

	"github.com/golang-jwt/jwt/v4"
)

// ProductItem represents an individual line item within a sale.
type ProductItem struct {
	DetalleID int     `json:"detalle_id"`
	Tipo      string  `json:"tipo"`
	ProductID int     `json:"product_id"`
	Cantidad  int     `json:"cantidad"`
	Precio    float64 `json:"precio"`
	Total     float64 `json:"total"`
}

// Cliente represents a customer entity with optional phone number.
type Cliente struct {
	ID       int    `json:"id"`
	Nombre   string `json:"nombre"`
	Telefono int    `json:"telefono"`
}

// User represents a system user entity without password material.
type User struct {
	ID          int        `json:"id"`
	Username    string     `json:"username"`
	Rol         string     `json:"rol"`
	Activo      bool       `json:"activo"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// AuditLog represents an immutable security or operational audit event.
type AuditLog struct {
	ID        int                    `json:"id"`
	UsuarioID *int                   `json:"usuario_id,omitempty"`
	Username  string                 `json:"username"`
	Rol       string                 `json:"rol"`
	Accion    string                 `json:"accion"`
	Entidad   string                 `json:"entidad"`
	EntidadID string                 `json:"entidad_id,omitempty"`
	Detalles  map[string]interface{} `json:"detalles,omitempty"`
	IP        string                 `json:"ip,omitempty"`
	UserAgent string                 `json:"user_agent,omitempty"`
	Resultado string                 `json:"resultado"`
	CreatedAt time.Time              `json:"created_at"`
}

// TokenClaims represents authenticated JWT claims.
type TokenClaims struct {
	UserID   int    `json:"user_id,omitempty"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
	jwt.RegisteredClaims
}

// ComboProducto represents a component inside a combo product.
type ComboProducto struct {
	ComboID    int `json:"combo_id,omitempty"`
	ProductoID int `json:"producto_id"`
	Cantidad   int `json:"cantidad"`
}

// Producto represents a catalog product or combo entity.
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

// Vendedor represents a sales vendor entity.
type Vendedor struct {
	ID     int    `json:"id"`
	Nombre string `json:"nombre"`
}

// EventConfig represents shared event settings and operational feature toggles managed by admins.
type EventConfig struct {
	FechaEntrega            string `json:"fecha_entrega"`
	LugarRetiro             string `json:"lugar_retiro"`
	VentasHabilitadas       bool   `json:"ventas_habilitadas"`
	EdicionVentasHabilitada bool   `json:"edicion_ventas_habilitada"`
	DonacionesHabilitadas   bool   `json:"donaciones_habilitadas"`
	MensajeCierre           string `json:"mensaje_cierre"`
}

// Donacion represents a monetary donation without products or vendor association.
type Donacion struct {
	ID            int       `json:"id"`
	Nombre        string    `json:"nombre"`
	Telefono      *int      `json:"telefono"`
	Monto         float64   `json:"monto"`
	PaymentMethod string    `json:"payment_method"`
	Estado        string    `json:"estado"`
	CreatedAt     time.Time `json:"created_at"`
}

// DonationSummary aggregates monetary totals and counts for donations.
type DonationSummary struct {
	Count         int     `json:"donaciones_cantidad"`
	Efectivo      float64 `json:"donaciones_efectivo"`
	Transferencia float64 `json:"donaciones_transferencia"`
	Total         float64 `json:"donaciones_total"`
}
