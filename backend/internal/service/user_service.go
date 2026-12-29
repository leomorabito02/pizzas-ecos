package service

import (
	"context"
	"fmt"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
	"pizzas-ecos/internal/security"
)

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

func (s *userService) UpdateUser(ctx context.Context, id int, username, password, role string) error {
	var hash string
	if password != "" {
		var err error
		hash, err = security.HashPassword(password)
		if err != nil {
			return fmt.Errorf("hashing password: %w", err)
		}
	}
	return s.userRepo.Update(ctx, id, username, hash, role)
}

func (s *userService) DeleteUser(ctx context.Context, id int) error {
	return s.userRepo.Delete(ctx, id)
}
