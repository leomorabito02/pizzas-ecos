package service

import (
	"context"
	"fmt"
	"strings"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
	"pizzas-ecos/internal/security"
)

const errCountSuperadminsFmt = "counting active superadmins: %w"

type userService struct {
	userRepo repository.UserRepository
}

// NewUserService constructs a UserService.
func NewUserService(userRepo repository.UserRepository) UserService {
	return &userService{userRepo: userRepo}
}

func (s *userService) ListUsers(ctx context.Context) ([]domain.User, error) {
	return s.userRepo.List(ctx)
}

func (s *userService) CreateUser(ctx context.Context, username, password, role string) (int, error) {
	exists, err := s.userRepo.ExistsByUsername(ctx, username)
	if err != nil {
		return 0, fmt.Errorf("checking user existence: %w", err)
	}
	if exists {
		return 0, fmt.Errorf("%w: el usuario ya existe", domain.ErrConflict)
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return 0, fmt.Errorf("hashing password: %w", err)
	}

	return s.userRepo.Create(ctx, username, hash, role)
}

func (s *userService) UpdateUser(ctx context.Context, actorID, id int, username, password, role string, activo *bool) error {
	if actorID > 0 && actorID == id && activo != nil && !*activo {
		return fmt.Errorf("%w: no podés desactivar tu propio usuario", domain.ErrValidation)
	}

	target, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	losingSuperadmin := strings.EqualFold(target.Rol, "superadmin") && target.Activo &&
		(!strings.EqualFold(role, "superadmin") || (activo != nil && !*activo))

	if losingSuperadmin {
		count, err := s.userRepo.CountActiveByRole(ctx, "superadmin")
		if err != nil {
			return fmt.Errorf(errCountSuperadminsFmt, err)
		}
		if count <= 1 {
			return fmt.Errorf("%w: debe quedar al menos un superadmin activo", domain.ErrValidation)
		}
	}

	var hash string
	if password != "" {
		hash, err = security.HashPassword(password)
		if err != nil {
			return fmt.Errorf("hashing password: %w", err)
		}
	}
	return s.userRepo.Update(ctx, id, username, hash, role, activo)
}

func (s *userService) SetUserActive(ctx context.Context, actorID, id int, activo bool) error {
	if !activo && actorID > 0 && actorID == id {
		return fmt.Errorf("%w: no podés desactivar tu propio usuario", domain.ErrValidation)
	}

	if !activo {
		target, err := s.userRepo.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if strings.EqualFold(target.Rol, "superadmin") && target.Activo {
			count, err := s.userRepo.CountActiveByRole(ctx, "superadmin")
			if err != nil {
				return fmt.Errorf(errCountSuperadminsFmt, err)
			}
			if count <= 1 {
				return fmt.Errorf("%w: no se puede desactivar el último superadmin activo", domain.ErrValidation)
			}
		}
	}

	return s.userRepo.SetActive(ctx, id, activo)
}

func (s *userService) DeleteUser(ctx context.Context, actorID, id int) error {
	if actorID > 0 && actorID == id {
		return fmt.Errorf("%w: no podés eliminar tu propio usuario", domain.ErrValidation)
	}

	target, err := s.userRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if strings.EqualFold(target.Rol, "superadmin") && target.Activo {
		count, err := s.userRepo.CountActiveByRole(ctx, "superadmin")
		if err != nil {
			return fmt.Errorf(errCountSuperadminsFmt, err)
		}
		if count <= 1 {
			return fmt.Errorf("%w: no se puede eliminar el último superadmin activo", domain.ErrValidation)
		}
	}

	return s.userRepo.Delete(ctx, id)
}
