package service

import (
	"context"
	"fmt"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type dataService struct {
	txManager    repository.TxManager
	vendorRepo   repository.VendorRepository
	customerRepo repository.CustomerRepository
	productRepo  repository.ProductRepository
	adminRepo    repository.AdminRepository
}

// NewDataService constructs a DataService.
func NewDataService(
	txManager repository.TxManager,
	vendorRepo repository.VendorRepository,
	customerRepo repository.CustomerRepository,
	productRepo repository.ProductRepository,
	adminRepo repository.AdminRepository,
) DataService {
	return &dataService{
		txManager:    txManager,
		vendorRepo:   vendorRepo,
		customerRepo: customerRepo,
		productRepo:  productRepo,
		adminRepo:    adminRepo,
	}
}

func (s *dataService) GetInitialData(ctx context.Context) (*domain.DataResponse, error) {
	vendedores, err := s.vendorRepo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing vendors: %w", err)
	}

	clientesPorVendedor, err := s.customerRepo.GetByVendor(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing customers by vendor: %w", err)
	}

	productos, err := s.productRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing products: %w", err)
	}

	return &domain.DataResponse{
		Vendedores:          vendedores,
		ClientesPorVendedor: clientesPorVendedor,
		Productos:           productos,
	}, nil
}

// ClearDatabase removes operational data atomically inside a transaction while preserving users.
func (s *dataService) ClearDatabase(ctx context.Context) error {
	return s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.adminRepo.ClearOperationalData(txCtx)
	})
}
