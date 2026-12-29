package controller

import (
	"net/http"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

// UserController handles administrative HTTP requests for system users.
type UserController struct {
	userService service.UserService
}

// NewUserController constructs a UserController.
func NewUserController(userService service.UserService) *UserController {
	return &UserController{userService: userService}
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

	userID, err := c.userService.CreateUser(r.Context(), req.Username, req.Password, "admin")
	if err != nil {
		logger.Error("CreateUser failed", "USER_CREATE_ERROR", map[string]interface{}{"error": err.Error()})
		writeServiceError(w, err, "Error al crear usuario")
		return
	}

	logger.Info("User created", map[string]interface{}{"usuario_id": userID, "rol": "admin"})
	domain.WriteSuccess(w, http.StatusCreated, map[string]interface{}{"id": userID}, "Usuario creado como admin")
}

// Update handles PUT /api/v1/usuarios/{id}.
func (c *UserController) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de usuario inválido")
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

	if err := c.userService.UpdateUser(r.Context(), id, req.Username, req.Password, req.Rol); err != nil {
		logger.Error("UpdateUser failed", "USER_UPDATE_ERROR", map[string]interface{}{"usuario_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al actualizar usuario")
		return
	}

	logger.Info("User updated", map[string]interface{}{"usuario_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Usuario actualizado")
}

// Delete handles DELETE /api/v1/usuarios/{id}.
func (c *UserController) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		domain.WriteError(w, domain.APIErrBadRequest, "ID de usuario inválido")
		return
	}

	if err := c.userService.DeleteUser(r.Context(), id); err != nil {
		logger.Error("DeleteUser failed", "USER_DELETE_ERROR", map[string]interface{}{"usuario_id": id, "error": err.Error()})
		writeServiceError(w, err, "Error al eliminar usuario")
		return
	}

	logger.Info("User deleted", map[string]interface{}{"usuario_id": id})
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"id": id}, "Usuario eliminado")
}
