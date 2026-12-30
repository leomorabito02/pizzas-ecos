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
	configRepo   repository.ConfigRepository
}

// NewDataService constructs a DataService.
func NewDataService(
	txManager repository.TxManager,
	vendorRepo repository.VendorRepository,
	customerRepo repository.CustomerRepository,
	productRepo repository.ProductRepository,
	adminRepo repository.AdminRepository,
	configRepo repository.ConfigRepository,
) DataService {
	return &dataService{
		txManager:    txManager,
		vendorRepo:   vendorRepo,
		customerRepo: customerRepo,
		productRepo:  productRepo,
		adminRepo:    adminRepo,
		configRepo:   configRepo,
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

	var eventCfg domain.EventConfig
	if s.configRepo != nil {
		cfg, err := s.configRepo.GetEventConfig(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting event config: %w", err)
		}
		eventCfg = cfg
	}

	return &domain.DataResponse{
		Vendedores:          vendedores,
		ClientesPorVendedor: clientesPorVendedor,
		Productos:           productos,
		Config:              eventCfg,
	}, nil
}

func (s *dataService) GetEventConfig(ctx context.Context) (domain.EventConfig, error) {
	if s.configRepo == nil {
		return domain.EventConfig{}, nil
	}
	return s.configRepo.GetEventConfig(ctx)
}

func (s *dataService) UpdateEventConfig(ctx context.Context, req *domain.UpdateEventConfigRequest) (domain.EventConfig, error) {
	cfg := domain.EventConfig{
		FechaEntrega: req.FechaEntrega,
		LugarRetiro:  req.LugarRetiro,
	}
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.configRepo.SaveEventConfig(txCtx, cfg)
	})
	if err != nil {
		return domain.EventConfig{}, fmt.Errorf("saving event config: %w", err)
	}
	return cfg, nil
}

// ClearDatabase removes operational data atomically inside a transaction while preserving users.
func (s *dataService) ClearDatabase(ctx context.Context) error {
	return s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.adminRepo.ClearOperationalData(txCtx)
	})
}
