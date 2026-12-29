package service

import (
	"context"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type productService struct {
	txManager   repository.TxManager
	productRepo repository.ProductRepository
}

// NewProductService constructs a ProductService.
func NewProductService(txManager repository.TxManager, productRepo repository.ProductRepository) ProductService {
	return &productService{txManager: txManager, productRepo: productRepo}
}

func (s *productService) ListProducts(ctx context.Context) ([]domain.Producto, error) {
	return s.productRepo.ListActive(ctx)
}

func (s *productService) CreateProduct(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	var id int64
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		var createErr error
		id, createErr = s.productRepo.Create(txCtx, req)
		return createErr
	})
	return id, err
}

func (s *productService) UpdateProduct(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	return s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.productRepo.Update(txCtx, id, req)
	})
}

func (s *productService) DeleteProduct(ctx context.Context, id int) error {
	return s.productRepo.SoftDelete(ctx, id)
}
