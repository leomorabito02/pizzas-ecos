package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type vendorService struct {
	vendorRepo repository.VendorRepository
	cache      *CatalogCache
}

// NewVendorService constructs a VendorService.
func NewVendorService(vendorRepo repository.VendorRepository) VendorService {
	return &vendorService{vendorRepo: vendorRepo}
}

// NewCachedVendorService constructs a VendorService backed by a shared short-TTL CatalogCache.
func NewCachedVendorService(vendorRepo repository.VendorRepository, cache *CatalogCache) VendorService {
	return &vendorService{vendorRepo: vendorRepo, cache: cache}
}

func (s *vendorService) ListVendors(ctx context.Context) ([]domain.Vendedor, error) {
	if cached, ok := s.cache.GetVendors(); ok {
		return cached, nil
	}
	list, err := s.vendorRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	s.cache.SetVendors(list)
	return list, nil
}

func (s *vendorService) CreateVendor(ctx context.Context, nombre string) (int64, error) {
	id, err := s.vendorRepo.Create(ctx, nombre)
	if err == nil {
		s.cache.InvalidateVendors()
	}
	return id, err
}

func (s *vendorService) UpdateVendor(ctx context.Context, id int, nombre string) error {
	err := s.vendorRepo.Update(ctx, id, nombre)
	if err == nil {
		s.cache.InvalidateVendors()
	}
	return err
}

func (s *vendorService) DeleteVendor(ctx context.Context, id int) error {
	err := s.vendorRepo.Delete(ctx, id)
	if err == nil {
		s.cache.InvalidateVendors()
	}
	return err
}
