package controller

import (
	"net/http"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// ProductController handles HTTP requests for products and combos.
type ProductController struct {
	productService service.ProductService
}

// NewProductController constructs a ProductController.
func NewProductController(productService service.ProductService) *ProductController {
	return &ProductController{productService: productService}
}

// List handles GET /api/v1/productos.
func (c *ProductController) List(w http.ResponseWriter, r *http.Request) {
	productos, err := c.productService.ListProducts(r.Context())
	if err != nil {
		logger.Error("ListProducts failed", "PRODUCTS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener productos")
		return
	}
	if productos == nil {
		productos = []domain.Producto{}
	}
	domain.WriteSuccess(w, http.StatusOK, productos, "")
}

// Create handles POST /api/v1/productos.
func (c *ProductController) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateProductRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateCreateProduct(&req); !res.IsValid() {
		logger.Warn("CreateProduct validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	id, err := c.productService.CreateProduct(r.Context(), &req)
	if err != nil {
		logger.Error("CreateProduct failed", "PRODUCT_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al crear producto")
		return
	}

	logger.Info("Product created", map[string]interface{}{"producto_id": id})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": id}, "Producto creado")
}

// Update handles PUT /api/v1/productos/{id}.
func (c *ProductController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de producto inválido")
		return
	}

	var req domain.UpdateProductRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateUpdateProduct(id, &req); !res.IsValid() {
		logger.Warn("UpdateProduct validation failed", map[string]interface{}{"producto_id": id, "errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	if err := c.productService.UpdateProduct(r.Context(), id, &req); err != nil {
		logger.Error("UpdateProduct failed", "PRODUCT_UPDATE_ERROR", map[string]interface{}{"producto_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar producto")
		return
	}

	logger.Info("Product updated", map[string]interface{}{"producto_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Producto actualizado")
}

// Delete handles DELETE /api/v1/productos/{id}.
func (c *ProductController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de producto inválido")
		return
	}

	if err := c.productService.DeleteProduct(r.Context(), id); err != nil {
		logger.Warn("DeleteProduct failed", map[string]interface{}{"producto_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al eliminar producto")
		return
	}

	logger.Info("Product deleted", map[string]interface{}{"producto_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Producto eliminado")
}
