package service
	
import (
	"context"
	"fmt"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/repository"
	"pizzas-ecos/internal/security"
)

type authService struct {
	userRepo   repository.UserRepository
	jwtManager *security.JWTManager
}

// NewAuthService constructs an AuthService.
func NewAuthService(userRepo repository.UserRepository, jwtManager *security.JWTManager) AuthService {
	return &authService{
		userRepo:   userRepo,
		jwtManager: jwtManager,
	}
}

// Login validates credentials against stored bcrypt hashes, checks active status,
// updates last_login_at, and returns a signed HS256 JWT.
func (s *authService) Login(ctx context.Context, username, password string) (*domain.LoginResponse, error) {
	user, passwordHash, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}

	if !security.VerifyPassword(passwordHash, password) {
		return nil, domain.ErrUnauthorized
	}

	if !user.Activo {
		return nil, fmt.Errorf("%w: tu cuenta se encuentra desactivada", domain.ErrForbidden)
	}

	token, err := s.jwtManager.Generate(*user)
	if err != nil {
		return nil, fmt.Errorf("generating token: %w", err)
	}

	if err := s.userRepo.UpdateLastLogin(ctx, user.ID); err != nil {
		logger.Warn("UpdateLastLogin failed", map[string]interface{}{"user_id": user.ID, "error": err.Error()})
	}

	return &domain.LoginResponse{
		Token: token,
		User:  *user,
	}, nil
}
