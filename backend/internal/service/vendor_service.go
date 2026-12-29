package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type vendorService struct {
	vendorRepo repository.VendorRepository
}

// NewVendorService constructs a VendorService.
func NewVendorService(vendorRepo repository.VendorRepository) VendorService {
	return &vendorService{vendorRepo: vendorRepo}
}

func (s *vendorService) ListVendors(ctx context.Context) ([]domain.Vendedor, error) {
	return s.vendorRepo.List(ctx)
}

func (s *vendorService) CreateVendor(ctx context.Context, nombre string) (int64, error) {
	return s.vendorRepo.Create(ctx, nombre)
}

func (s *vendorService) UpdateVendor(ctx context.Context, id int, nombre string) error {
	return s.vendorRepo.Update(ctx, id, nombre)
}

func (s *vendorService) DeleteVendor(ctx context.Context, id int) error {
	return s.vendorRepo.Delete(ctx, id)
}
