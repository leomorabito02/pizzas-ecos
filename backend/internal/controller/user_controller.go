package controller

import (
	"net/http"
	"strconv"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// UserController handles administrative HTTP requests for system users.
type UserController struct {
	userService service.UserService
	audit       *AuditRecorder
}

// NewUserController constructs a UserController.
func NewUserController(userService service.UserService) *UserController {
	return &UserController{userService: userService}
}

// WithAudit attaches an AuditRecorder to log user administration actions.
func (c *UserController) WithAudit(audit *AuditRecorder) *UserController {
	c.audit = audit
	return c
}

func actorIDFromRequest(r *http.Request) int {
	if claims, ok := middleware.AuthUserFromContext(r.Context()); ok {
		return claims.UserID
	}
	return 0
}

// List handles GET /api/v1/usuarios.
func (c *UserController) List(w http.ResponseWriter, r *http.Request) {
	usuarios, err := c.userService.ListUsers(r.Context())
	if err != nil {
		logger.Error("ListUsers failed", "USERS_LIST_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al obtener usuarios")
		return
	}
	if usuarios == nil {
		usuarios = []domain.User{}
	}
	domain.WriteSuccess(w, http.StatusOK, usuarios, "Usuarios obtenidos")
}

// Create handles POST /api/v1/usuarios.
func (c *UserController) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateUserRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateCreateUser(&req); !res.IsValid() {
		// Never log password material.
		logger.Warn("CreateUser validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	userID, err := c.userService.CreateUser(r.Context(), req.Username, req.Password, req.Rol)
	if err != nil {
		logger.Error("CreateUser failed", "USER_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al crear usuario")
		return
	}

	c.audit.Record(r, "USER_CREATE", "usuario", strconv.Itoa(userID), map[string]interface{}{
		"target_username": req.Username,
		"rol":             req.Rol,
	}, "ok")
	logger.Info("User created", map[string]interface{}{"usuario_id": userID, "rol": req.Rol})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": userID}, "Usuario creado exitosamente")
}

const errInvalidUserID = "ID de usuario inválido"

// Update handles PUT /api/v1/usuarios/{id}.
func (c *UserController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, errInvalidUserID)
		return
	}

	var req domain.UpdateUserRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateUpdateUser(&req); !res.IsValid() {
		logger.Warn("UpdateUser validation failed", map[string]interface{}{"usuario_id": id, "errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	if err := c.userService.UpdateUser(r.Context(), actorIDFromRequest(r), id, req.Username, req.Password, req.Rol, req.Activo); err != nil {
		logger.Error("UpdateUser failed", "USER_UPDATE_ERROR", map[string]interface{}{"usuario_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar usuario")
		return
	}

	details := map[string]interface{}{
		"target_username":  req.Username,
		"rol":              req.Rol,
		"password_changed": req.Password != "",
	}
	if req.Activo != nil {
		details["activo"] = *req.Activo
	}
	c.audit.Record(r, "USER_UPDATE", "usuario", strconv.Itoa(id), details, "ok")
	logger.Info("User updated", map[string]interface{}{"usuario_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Usuario actualizado")
}

// SetStatus handles PUT /api/v1/usuarios/{id}/estado.
func (c *UserController) SetStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, errInvalidUserID)
		return
	}

	var req domain.SetUserStatusRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if err := c.userService.SetUserActive(r.Context(), actorIDFromRequest(r), id, req.Activo); err != nil {
		logger.Warn("SetUserActive failed", map[string]interface{}{"usuario_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar estado del usuario")
		return
	}

	c.audit.Record(r, "USER_STATUS_CHANGE", "usuario", strconv.Itoa(id), map[string]interface{}{
		"activo": req.Activo,
	}, "ok")
	msg := "Usuario desactivado"
	if req.Activo {
		msg = "Usuario activado"
	}
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id, "activo": req.Activo}, msg)
}

// Delete handles DELETE /api/v1/usuarios/{id}.
func (c *UserController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, errInvalidUserID)
		return
	}

	if err := c.userService.DeleteUser(r.Context(), actorIDFromRequest(r), id); err != nil {
		logger.Error("DeleteUser failed", "USER_DELETE_ERROR", map[string]interface{}{"usuario_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al eliminar usuario")
		return
	}

	c.audit.Record(r, "USER_DELETE", "usuario", strconv.Itoa(id), nil, "ok")
	logger.Info("User deleted", map[string]interface{}{"usuario_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Usuario eliminado")
}
