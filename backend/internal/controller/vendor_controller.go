package controller

import (
	"net/http"
	"strconv"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// VendorController handles HTTP requests for sales vendors.
type VendorController struct {
	vendorService service.VendorService
	audit         *AuditRecorder
}

// NewVendorController constructs a VendorController.
func NewVendorController(vendorService service.VendorService) *VendorController {
	return &VendorController{vendorService: vendorService}
}

// WithAudit attaches an AuditRecorder to log vendor mutations.
func (c *VendorController) WithAudit(audit *AuditRecorder) *VendorController {
	c.audit = audit
	return c
}

// List handles GET /api/v1/vendedores.
func (c *VendorController) List(w http.ResponseWriter, r *http.Request) {
	vendedores, err := c.vendorService.ListVendors(r.Context())
	if err != nil {
		logger.Error("ListVendors failed", "VENDORS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener vendedores")
		return
	}
	if vendedores == nil {
		vendedores = []domain.Vendedor{}
	}
	domain.WriteSuccess(w, http.StatusOK, vendedores, "")
}

// Create handles POST /api/v1/vendedores.
func (c *VendorController) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.VendorRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateVendor(&req); !res.IsValid() {
		logger.Warn("CreateVendor validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	id, err := c.vendorService.CreateVendor(r.Context(), req.Nombre)
	if err != nil {
		logger.Error("CreateVendor failed", "VENDOR_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al crear vendedor")
		return
	}

	c.audit.Record(r, "VENDOR_CREATE", "vendedor", strconv.FormatInt(id, 10), map[string]interface{}{
		"nombre": req.Nombre,
	}, "ok")
	logger.Info("Vendor created", map[string]interface{}{"vendedor_id": id})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": id}, "Vendedor creado")
}

// Update handles PUT /api/v1/vendedores/{id}.
func (c *VendorController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de vendedor inválido")
		return
	}

	var req domain.VendorRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateVendor(&req); !res.IsValid() {
		logger.Warn("UpdateVendor validation failed", map[string]interface{}{"vendedor_id": id, "errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	if err := c.vendorService.UpdateVendor(r.Context(), id, req.Nombre); err != nil {
		logger.Error("UpdateVendor failed", "VENDOR_UPDATE_ERROR", map[string]interface{}{"vendedor_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar vendedor")
		return
	}

	c.audit.Record(r, "VENDOR_UPDATE", "vendedor", strconv.Itoa(id), map[string]interface{}{
		"nombre": req.Nombre,
	}, "ok")
	logger.Info("Vendor updated", map[string]interface{}{"vendedor_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Vendedor actualizado")
}

// Delete handles DELETE /api/v1/vendedores/{id}.
func (c *VendorController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de vendedor inválido")
		return
	}

	if err := c.vendorService.DeleteVendor(r.Context(), id); err != nil {
		logger.Warn("DeleteVendor failed", map[string]interface{}{"vendedor_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al eliminar vendedor")
		return
	}

	c.audit.Record(r, "VENDOR_DELETE", "vendedor", strconv.Itoa(id), nil, "ok")
	logger.Info("Vendor deleted", map[string]interface{}{"vendedor_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Vendedor eliminado")
}
