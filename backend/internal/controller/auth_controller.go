package controller

import (
	"net/http"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/middleware"
	"pizzas-ecos/internal/service"
	"pizzas-ecos/internal/validator"
)

const sessionCookieMaxAge = 8 * 3600 // 8 hours, matching JWT TTL

// AuthController handles authentication and session lifecycle requests.
type AuthController struct {
	authService service.AuthService
}

// NewAuthController constructs an AuthController.
func NewAuthController(authService service.AuthService) *AuthController {
	return &AuthController{authService: authService}
}

// Login handles POST /api/v1/auth/login, issuing HttpOnly SameSite=Lax + CSRF cookies.
func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	var req domain.LoginRequest
	if !decodeJSONStrict(w, r, &req) {
		return
	}

	if res := validator.SanitizeAndValidateLogin(&req); !res.IsValid() {
		logger.Warn("Login validation failed", map[string]interface{}{"errors": res.Message()})
		domain.WriteError(w, domain.APIErrBadRequest, res.Message())
		return
	}

	resp, err := c.authService.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		logger.Warn("Login failed", map[string]interface{}{"reason": "invalid_credentials"})
		writeServiceError(w, err, "Error de autenticación")
		return
	}

	secure := middleware.IsSecureRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.AuthCookieName,
		Value:    resp.Token,
		Path:     "/",
		MaxAge:   sessionCookieMaxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.CSRFCookieName,
		Value:    middleware.GenerateCSRFToken(),
		Path:     "/",
		MaxAge:   sessionCookieMaxAge,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})

	logger.Info("Login succeeded", map[string]interface{}{"user_id": resp.User.ID, "rol": resp.User.Rol})
	domain.WriteSuccess(w, http.StatusOK, resp, "Autenticado")
}

// Me handles GET /api/v1/auth/me returning the authenticated user without exposing the JWT to JS.
func (c *AuthController) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		domain.WriteError(w, domain.APIErrUnauthorized, "No autenticado")
		return
	}

	// Ensure a readable CSRF cookie is present for subsequent cookie-authenticated mutations.
	if _, err := r.Cookie(middleware.CSRFCookieName); err != nil {
		http.SetCookie(w, &http.Cookie{
			Name:     middleware.CSRFCookieName,
			Value:    middleware.GenerateCSRFToken(),
			Path:     "/",
			MaxAge:   sessionCookieMaxAge,
			HttpOnly: false,
			Secure:   middleware.IsSecureRequest(r),
			SameSite: http.SameSiteLaxMode,
		})
	}

	domain.WriteSuccess(w, http.StatusOK, domain.User{
		ID:       claims.UserID,
		Username: claims.Username,
		Rol:      claims.Rol,
	}, "")
}

// Logout handles POST /api/v1/auth/logout clearing auth and CSRF cookies.
func (c *AuthController) Logout(w http.ResponseWriter, r *http.Request) {
	secure := middleware.IsSecureRequest(r)
	for _, name := range []string{middleware.AuthCookieName, middleware.CSRFCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: name == middleware.AuthCookieName,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
	domain.WriteSuccess(w, http.StatusOK, map[string]interface{}{"logged_out": true}, "Sesión cerrada")
}
