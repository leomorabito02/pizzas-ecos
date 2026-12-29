package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"

	"pizzas-ecos/database"
	"pizzas-ecos/errors"
	"pizzas-ecos/httputil"
	"pizzas-ecos/logger"
	"pizzas-ecos/middleware"
	"pizzas-ecos/models"
	"pizzas-ecos/services"
	"pizzas-ecos/validators"
)

// VentaController maneja requests relacionados con ventas
type VentaController struct {
	ventaService services.VentaServiceInterface
}

func NewVentaController() *VentaController {
	return &VentaController{
		ventaService: &services.VentaService{},
	}
}

// CrearVenta crea una nueva venta
func (c *VentaController) CrearVenta(w http.ResponseWriter, r *http.Request) {
	var req models.VentaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("CrearVenta: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar request completo
	validation := validators.ValidateVentaRequestCompleto(&req)
	if !validation.IsValid() {
		logger.Warn("CrearVenta: Validación fallida", map[string]interface{}{
			"errors": validation.GetMessage(),
			"request_data": map[string]interface{}{
				"vendedor":         req.Vendedor,
				"cliente":          req.Cliente,
				"telefono_cliente": req.TelefonoCliente,
				"payment_method":   req.PaymentMethod,
				"estado":           req.Estado,
				"tipo_entrega":     req.TipoEntrega,
				"items_count":      len(req.Items),
			},
		})
		errors.WriteError(w, errors.ErrBadRequest, validation.GetMessage())
		return
	}

	// Crear venta
	ventaID, err := c.ventaService.CrearVenta(&req)
	if err != nil {
		logger.Error("CrearVenta: Error al crear", "VENTA_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al crear venta")
		return
	}

	logger.Info("CrearVenta: Venta creada exitosamente", map[string]interface{}{"venta_id": ventaID})
	errors.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": ventaID}, "Venta creada")
}

// ActualizarVenta actualiza una venta existente
func (c *VentaController) ActualizarVenta(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	ventaID, err := strconv.Atoi(idStr)
	if err != nil || ventaID <= 0 {
		logger.Warn("ActualizarVenta: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de venta inválido")
		return
	}

	var req map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("ActualizarVenta: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Log del request completo
	logger.Info("ActualizarVenta: Payload recibido", req)

	// Extraer campos con validación
	estado, _ := req["estado"].(string)
	paymentMethod, _ := req["payment_method"].(string)
	tipoEntrega, _ := req["tipo_entrega"].(string)

	var productosEliminar []int
	if eliminar, ok := req["productos_eliminar"].([]interface{}); ok {
		for _, id := range eliminar {
			if idVal, ok := id.(float64); ok {
				productosEliminar = append(productosEliminar, int(idVal))
			}
		}
	}

	var productos []map[string]interface{}
	if productosArr, ok := req["productos"].([]interface{}); ok {
		for _, p := range productosArr {
			if pMap, ok := p.(map[string]interface{}); ok {
				productos = append(productos, pMap)
			}
		}
	}

	// Actualizar venta
	err = c.ventaService.ActualizarVenta(ventaID, estado, paymentMethod, tipoEntrega, productosEliminar, productos)
	if err != nil {
		logger.Error("ActualizarVenta: Error al actualizar", "VENTA_UPDATE_ERROR", map[string]interface{}{
			"venta_id": ventaID,
			"error":    err.Error(),
		})
		errors.WriteError(w, errors.ErrServerError, "Error al actualizar venta")
		return
	}

	// Manejar actualización del cliente (SIEMPRE, si viene en el payload)
	if clienteRaw, ok := req["cliente"].(string); ok {
		clienteRaw = strings.TrimSpace(clienteRaw)
		if clienteRaw == "" {
			logger.Warn("ActualizarVenta: Cliente vacío", map[string]interface{}{"venta_id": ventaID})
			errors.WriteError(w, errors.ErrBadRequest, "El cliente no puede estar vacío")
			return
		}

		// Obtener teléfono si fue enviado en el payload
		var telPtr *int
		var telEnviado bool
		var telInt int
		if telRaw, exists := req["telefono_cliente"]; exists && telRaw != nil {
			telEnviado = true
			if telFloat, ok2 := telRaw.(float64); ok2 {
				telInt = int(telFloat)
				if telInt != 0 { // Solo asignar puntero si no es 0
					telPtr = &telInt
				}
			} else if telString, ok3 := telRaw.(string); ok3 {
				// Fallback por si llega como string en algún caso
				if telString == "" {
					telInt = 0
				} else if num, err := strconv.Atoi(telString); err == nil {
					telInt = num
					if telInt != 0 {
						telPtr = &telInt
					}
				}
			}
		}

		// Obtener o crear cliente
		id, existingTel, found, err := database.GetClienteByNombre(clienteRaw)
		if err == nil && found {
			// Cliente existe: actualizar teléfono si fue enviado y es diferente
			if telEnviado && telInt != existingTel {
				if err := database.UpdateClienteTelefono(id, telPtr); err != nil {
					logger.Error("ActualizarVenta: Error actualizando teléfono", "PHONE_UPDATE_ERROR", map[string]interface{}{
						"cliente_id": id,
						"error":      err.Error(),
					})
				}
			}
			// Asociar venta a este cliente
			if err := database.UpdateVentaClienteID(ventaID, id); err != nil {
				logger.Error("ActualizarVenta: Error asignando cliente a venta", "VENTA_CLIENT_ASSIGN_ERROR", map[string]interface{}{
					"venta_id":   ventaID,
					"cliente_id": id,
					"error":      err.Error(),
				})
				errors.WriteError(w, errors.ErrServerError, "Error al asignar cliente a venta")
				return
			}
		} else {
			// Cliente no existe: crear con teléfono opcional
			newID, err := database.CreateClienteWithTelefono(clienteRaw, telPtr)
			if err != nil {
				logger.Error("ActualizarVenta: Error creando cliente", "CLIENT_CREATE_ERROR", map[string]interface{}{
					"cliente": clienteRaw,
					"error":   err.Error(),
				})
				errors.WriteError(w, errors.ErrServerError, "Error al crear cliente")
				return
			}
			// Asociar venta a nuevo cliente
			if err := database.UpdateVentaClienteID(ventaID, newID); err != nil {
				logger.Error("ActualizarVenta: Error asignando nuevo cliente a venta", "VENTA_NEW_CLIENT_ASSIGN_ERROR", map[string]interface{}{
					"venta_id":   ventaID,
					"cliente_id": newID,
					"error":      err.Error(),
				})
				errors.WriteError(w, errors.ErrServerError, "Error al asignar cliente a venta")
				return
			}
		}

		logger.Info("ActualizarVenta: Cliente actualizado", map[string]interface{}{
			"venta_id": ventaID,
			"cliente":  clienteRaw,
		})
	}

	logger.Info("ActualizarVenta: Venta actualizada", map[string]interface{}{"venta_id": ventaID})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": ventaID}, "Venta actualizada")
}

// getPaginationParams extrae y calcula limit y offset de la query
func getPaginationParams(r *http.Request) (int, int) {
	limitStr := r.URL.Query().Get("limit")
	pageStr := r.URL.Query().Get("page")

	limit := 10 // por defecto
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

	page := 1
	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}

	offset := (page - 1) * limit
	return limit, offset
}

// ObtenerEstadisticas retorna estadísticas de ventas
func (c *VentaController) ObtenerEstadisticas(w http.ResponseWriter, r *http.Request) {
	limit, offset := getPaginationParams(r)
	stats, err := c.ventaService.ObtenerEstadisticas(limit, offset)
	if err != nil {
		logger.Error("ObtenerEstadisticas: Error", "STATS_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener estadísticas")
		return
	}

	errors.WriteSuccess(w, http.StatusOK, stats, "")
}

// ObtenerTodasVentas retorna todas las ventas (paginadas)
func (c *VentaController) ObtenerTodasVentas(w http.ResponseWriter, r *http.Request) {
	limit, offset := getPaginationParams(r)
	vendedor := r.URL.Query().Get("vendedor")
	ventas, err := c.ventaService.ObtenerTodasVentas(limit, offset, vendedor)
	if err != nil {
		logger.Error("ObtenerTodasVentas: Error", "VENTAS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener ventas")
		return
	}

	errors.WriteSuccess(w, http.StatusOK, ventas, "")
}

// ProductoController maneja requests relacionados con productos
type ProductoController struct {
	productoService services.ProductoServiceInterface
}

func NewProductoController() *ProductoController {
	return &ProductoController{
		productoService: &services.ProductoService{},
	}
}

// Listar obtiene lista de productos
func (c *ProductoController) Listar(w http.ResponseWriter, r *http.Request) {
	productos, err := c.productoService.ObtenerProductos()
	if err != nil {
		logger.Error("Listar productos: Error", "PRODUCTOS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener productos")
		return
	}

	if len(productos) == 0 {
		productos = []models.Producto{}
	}

	errors.WriteSuccess(w, http.StatusOK, productos, "")
}

// Crear crea un nuevo producto
func (c *ProductoController) Crear(w http.ResponseWriter, r *http.Request) {
	var req models.CrearProductoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Crear producto: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar request completo
	validation := validators.ValidateProductoRequestCompleto(&req)
	if !validation.IsValid() {
		logger.Warn("Crear producto: Validación fallida", map[string]interface{}{
			"errors": validation.GetMessage(),
		})
		errors.WriteError(w, errors.ErrBadRequest, validation.GetMessage())
		return
	}

	id, err := c.productoService.CrearProducto(&req)
	if err != nil {
		logger.Error("Crear producto: Error", "PRODUCTO_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al crear producto")
		return
	}

	logger.Info("Crear producto: Éxito", map[string]interface{}{"producto_id": id})
	errors.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": id}, "Producto creado")
}

// Actualizar actualiza un producto
func (c *ProductoController) Actualizar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		logger.Warn("Actualizar producto: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de producto inválido")
		return
	}

	var req models.ActualizarProductoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Actualizar producto: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar
	if req.TipoPizza == "" || req.Precio <= 0 {
		logger.Warn("Actualizar producto: Validación fallida", map[string]interface{}{
			"tipo_pizza": req.TipoPizza,
			"precio":     req.Precio,
		})
		errors.WriteError(w, errors.ErrBadRequest, "Tipo de pizza y precio requeridos")
		return
	}

	err = c.productoService.ActualizarProducto(id, &req)
	if err != nil {
		logger.Error("Actualizar producto: Error", "PRODUCTO_UPDATE_ERROR", map[string]interface{}{
			"producto_id": id,
			"error":       err.Error(),
		})
		errors.WriteError(w, errors.ErrServerError, "Error al actualizar producto")
		return
	}

	logger.Info("Actualizar producto: Éxito", map[string]interface{}{"producto_id": id})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Producto actualizado")
}

// Eliminar elimina un producto
func (c *ProductoController) Eliminar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		logger.Warn("Eliminar producto: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de producto inválido")
		return
	}

	err = c.productoService.EliminarProducto(id)
	if err != nil {
		logger.Warn("Eliminar producto: No encontrado", map[string]interface{}{"producto_id": id})
		errors.WriteError(w, errors.ErrNotFound, "Producto no encontrado")
		return
	}

	logger.Info("Eliminar producto: Éxito", map[string]interface{}{"producto_id": id})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Producto eliminado")
}

// VendedorController maneja requests relacionados con vendedores
type VendedorController struct {
	vendedorService services.VendedorServiceInterface
}

func NewVendedorController() *VendedorController {
	return &VendedorController{
		vendedorService: &services.VendedorService{},
	}
}

// Listar obtiene lista de vendedores
func (c *VendedorController) Listar(w http.ResponseWriter, r *http.Request) {
	vendedores, err := c.vendedorService.ObtenerVendedores()
	if err != nil {
		logger.Error("Listar vendedores: Error", "VENDEDORES_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener vendedores")
		return
	}

	if len(vendedores) == 0 {
		vendedores = []models.Vendedor{}
	}

	errors.WriteSuccess(w, http.StatusOK, vendedores, "")
}

// Crear crea un nuevo vendedor
func (c *VendedorController) Crear(w http.ResponseWriter, r *http.Request) {
	var req map[string]string
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Crear vendedor: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	nombre := req["nombre"]

	// Validar
	validation := validators.ValidateVendedorRequestCompleto(nombre)
	if !validation.IsValid() {
		logger.Warn("Crear vendedor: Validación fallida", map[string]interface{}{"errors": validation.GetMessage()})
		errors.WriteError(w, errors.ErrBadRequest, validation.GetMessage())
		return
	}

	id, err := c.vendedorService.CrearVendedor(nombre)
	if err != nil {
		logger.Error("Crear vendedor: Error", "VENDEDOR_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al crear vendedor")
		return
	}

	logger.Info("Crear vendedor: Éxito", map[string]interface{}{"vendedor_id": id})
	errors.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": id}, "Vendedor creado")
}

// Actualizar actualiza un vendedor
func (c *VendedorController) Actualizar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		logger.Warn("Actualizar vendedor: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de vendedor inválido")
		return
	}

	var req map[string]string
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Actualizar vendedor: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	nombre := req["nombre"]

	// Validar
	validation := validators.ValidateVendedorRequest(nombre)
	if !validation.IsValid() {
		logger.Warn("Actualizar vendedor: Validación fallida", map[string]interface{}{"errors": validation.Errors})
		errors.WriteError(w, errors.ErrBadRequest, validation.GetMessage())
		return
	}

	err = c.vendedorService.ActualizarVendedor(id, nombre)
	if err != nil {
		logger.Error("Actualizar vendedor: Error", "VENDEDOR_UPDATE_ERROR", map[string]interface{}{
			"vendedor_id": id,
			"error":       err.Error(),
		})
		errors.WriteError(w, errors.ErrServerError, "Error al actualizar vendedor")
		return
	}

	logger.Info("Actualizar vendedor: Éxito", map[string]interface{}{"vendedor_id": id})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Vendedor actualizado")
}

// Eliminar elimina un vendedor
func (c *VendedorController) Eliminar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil || id <= 0 {
		logger.Warn("Eliminar vendedor: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de vendedor inválido")
		return
	}

	err = c.vendedorService.EliminarVendedor(id)
	if err != nil {
		logger.Warn("Eliminar vendedor: No encontrado", map[string]interface{}{"vendedor_id": id})
		errors.WriteError(w, errors.ErrNotFound, "Vendedor no encontrado")
		return
	}

	logger.Info("Eliminar vendedor: Éxito", map[string]interface{}{"vendedor_id": id})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Vendedor eliminado")
}

// DataController maneja requests de datos generales
type DataController struct {
	dataService *services.DataService
}

func NewDataController() *DataController {
	return &DataController{
		dataService: &services.DataService{},
	}
}

// ObtenerData retorna vendedores, clientes y productos
func (c *DataController) ObtenerData(w http.ResponseWriter, r *http.Request) {
	data, err := c.dataService.ObtenerDataInicial()
	if err != nil {
		logger.Error("ObtenerData: Error", "DATA_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener datos")
		return
	}

	errors.WriteSuccess(w, http.StatusOK, data, "")
}

// LimpiarBaseDatos limpia todos los datos excepto usuarios
func (c *DataController) LimpiarBaseDatos(w http.ResponseWriter, r *http.Request) {
	err := c.dataService.LimpiarBaseDatos()
	if err != nil {
		logger.Error("LimpiarBaseDatos: Error", "DATABASE_CLEAR_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al limpiar la base de datos")
		return
	}

	logger.Info("LimpiarBaseDatos: Base de datos limpiada exitosamente", map[string]interface{}{})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"status": "cleared"}, "Base de datos limpiada exitosamente")
}

// AuthController maneja requests de autenticación
type AuthController struct {
	authService services.AuthServiceInterface
}

func NewAuthController() *AuthController {
	return &AuthController{
		authService: &services.AuthService{},
	}
}

// Login autentica usuario
func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Login: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar
	validation := validators.ValidateLoginRequest(req.Username, req.Password)
	if !validation.IsValid() {
		logger.Warn("Login: Validación fallida", map[string]interface{}{"errors": validation.Errors})
		errors.WriteError(w, errors.ErrBadRequest, validation.GetMessage())
		return
	}

	// Autenticar
	user, err := c.authService.AutenticarUsuario(req.Username, req.Password)
	if err != nil {
		logger.Warn("Login: Credenciales inválidas", map[string]interface{}{"username": req.Username})
		errors.WriteError(w, errors.ErrUnauthorized, "Usuario o contraseña incorrectos")
		return
	}

	// Generar JWT token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, models.TokenClaims{
		Username: user.Username,
		Rol:      user.Rol,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
		},
	})

	tokenString, err := token.SignedString(middleware.JWTSecret)
	if err != nil {
		logger.Error("Login: Error generando token", "TOKEN_GENERATION_ERROR", map[string]interface{}{
			"error": err.Error(),
		})
		errors.WriteError(w, errors.ErrServerError, "Error al generar token")
		return
	}

	// Retornar respuesta con token y usuario
	response := models.LoginResponse{
		Token: tokenString,
		User:  *user,
	}

	logger.Info("Login: Éxito", map[string]interface{}{"username": req.Username})
	errors.WriteSuccess(w, http.StatusOK, response, "Autenticado")
}

// UsuarioController maneja requests relacionados con usuarios
type UsuarioController struct {
	usuarioService *services.UsuarioService
}

func NewUsuarioController() *UsuarioController {
	return &UsuarioController{
		usuarioService: &services.UsuarioService{},
	}
}

// Listar obtiene todos los usuarios
func (c *UsuarioController) Listar(w http.ResponseWriter, r *http.Request) {
	usuarios, err := c.usuarioService.ObtenerTodos()
	if err != nil {
		logger.Error("Listar usuarios: Error al obtener", "USUARIOS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al obtener usuarios")
		return
	}

	logger.Info("Listar usuarios: Éxito", map[string]interface{}{"count": len(usuarios)})
	errors.WriteSuccess(w, http.StatusOK, usuarios, "Usuarios obtenidos")
}

// Crear crea un nuevo usuario (siempre como admin)
func (c *UsuarioController) Crear(w http.ResponseWriter, r *http.Request) {
	var req models.CreateUsuarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Crear usuario: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar
	if req.Username == "" || req.Password == "" {
		logger.Warn("Crear usuario: Validación fallida", map[string]interface{}{
			"username": req.Username,
			"password": req.Password,
		})
		errors.WriteError(w, errors.ErrBadRequest, "Username y password requeridos")
		return
	}

	// Crear usuario siempre como admin
	usuarioID, err := c.usuarioService.CrearUsuario(req.Username, req.Password, "admin")
	if err != nil {
		logger.Error("Crear usuario: Error al crear", "USUARIO_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al crear usuario")
		return
	}

	logger.Info("Crear usuario: Éxito", map[string]interface{}{"usuario_id": usuarioID, "username": req.Username, "rol": "admin"})
	errors.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": usuarioID}, "Usuario creado como admin")
}

// Actualizar actualiza un usuario existente
func (c *UsuarioController) Actualizar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	usuarioID, err := strconv.Atoi(idStr)
	if err != nil || usuarioID <= 0 {
		logger.Warn("Actualizar usuario: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de usuario inválido")
		return
	}

	var req models.UpdateUsuarioRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.Warn("Actualizar usuario: JSON inválido", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrBadRequest, "JSON inválido")
		return
	}

	// Validar
	if req.Username == "" || req.Rol == "" {
		logger.Warn("Actualizar usuario: Validación fallida", map[string]interface{}{
			"username": req.Username,
			"rol":      req.Rol,
		})
		errors.WriteError(w, errors.ErrBadRequest, "Username y rol requeridos")
		return
	}

	// Validar rol
	if req.Rol != "admin" && req.Rol != "vendedor" {
		logger.Warn("Actualizar usuario: Rol inválido", map[string]interface{}{"rol": req.Rol})
		errors.WriteError(w, errors.ErrBadRequest, "Rol debe ser 'admin' o 'vendedor'")
		return
	}

	// Actualizar usuario
	err = c.usuarioService.ActualizarUsuario(usuarioID, req.Username, req.Password, req.Rol)
	if err != nil {
		logger.Error("Actualizar usuario: Error al actualizar", "USUARIO_UPDATE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al actualizar usuario")
		return
	}

	logger.Info("Actualizar usuario: Éxito", map[string]interface{}{"usuario_id": usuarioID})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": usuarioID}, "Usuario actualizado")
}

// Eliminar elimina un usuario
func (c *UsuarioController) Eliminar(w http.ResponseWriter, r *http.Request) {
	// Extraer ID de parámetro de ruta
	idStr := httputil.GetParam(r, "id")
	usuarioID, err := strconv.Atoi(idStr)
	if err != nil || usuarioID <= 0 {
		logger.Warn("Eliminar usuario: ID inválido", map[string]interface{}{"id": idStr})
		errors.WriteError(w, errors.ErrBadRequest, "ID de usuario inválido")
		return
	}

	// Eliminar usuario
	err = c.usuarioService.EliminarUsuario(usuarioID)
	if err != nil {
		logger.Error("Eliminar usuario: Error al eliminar", "USUARIO_DELETE_ERROR", map[string]interface{}{"error": err.Error()})
		errors.WriteError(w, errors.ErrServerError, "Error al eliminar usuario")
		return
	}

	logger.Info("Eliminar usuario: Éxito", map[string]interface{}{"usuario_id": usuarioID})
	errors.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": usuarioID}, "Usuario eliminado")
}
