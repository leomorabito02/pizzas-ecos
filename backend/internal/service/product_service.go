package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type productService struct {
	txManager   repository.TxManager
	productRepo repository.ProductRepository
	cache       *CatalogCache
}

// NewProductService constructs a ProductService.
func NewProductService(txManager repository.TxManager, productRepo repository.ProductRepository) ProductService {
	return &productService{txManager: txManager, productRepo: productRepo}
}

// NewCachedProductService constructs a ProductService backed by a shared short-TTL CatalogCache.
func NewCachedProductService(txManager repository.TxManager, productRepo repository.ProductRepository, cache *CatalogCache) ProductService {
	return &productService{txManager: txManager, productRepo: productRepo, cache: cache}
}

func (s *productService) ListProducts(ctx context.Context) ([]domain.Producto, error) {
	if cached, ok := s.cache.GetProducts(); ok {
		return cached, nil
	}
	list, err := s.productRepo.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	s.cache.SetProducts(list)
	return list, nil
}

func (s *productService) CreateProduct(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	var id int64
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		var createErr error
		id, createErr = s.productRepo.Create(txCtx, req)
		return createErr
	})
	if err == nil {
		s.cache.InvalidateProducts()
	}
	return id, err
}

func (s *productService) UpdateProduct(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.productRepo.Update(txCtx, id, req)
	})
	if err == nil {
		s.cache.InvalidateProducts()
	}
	return err
}

func (s *productService) DeleteProduct(ctx context.Context, id int) error {
	err := s.productRepo.SoftDelete(ctx, id)
	if err == nil {
		s.cache.InvalidateProducts()
	}
	return err
}
