package service

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

func isTransientConnErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, driver.ErrBadConn) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unexpected eof") ||
		strings.Contains(msg, "bad connection") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "unnamed prepared statement")
}

type dataService struct {
	txManager    repository.TxManager
	vendorRepo   repository.VendorRepository
	customerRepo repository.CustomerRepository
	productRepo  repository.ProductRepository
	adminRepo    repository.AdminRepository
	configRepo   repository.ConfigRepository
	cache        *CatalogCache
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

// NewCachedDataService constructs a DataService backed by a shared short-TTL CatalogCache.
func NewCachedDataService(
	txManager repository.TxManager,
	vendorRepo repository.VendorRepository,
	customerRepo repository.CustomerRepository,
	productRepo repository.ProductRepository,
	adminRepo repository.AdminRepository,
	configRepo repository.ConfigRepository,
	cache *CatalogCache,
) DataService {
	return &dataService{
		txManager:    txManager,
		vendorRepo:   vendorRepo,
		customerRepo: customerRepo,
		productRepo:  productRepo,
		adminRepo:    adminRepo,
		configRepo:   configRepo,
		cache:        cache,
	}
}

// GetInitialData fetches vendors, customers-by-vendor, active products, and event config in parallel,
// retrying once on transient pooled connection drops (common with Neon serverless idle timeouts).
func (s *dataService) GetInitialData(ctx context.Context) (*domain.DataResponse, error) {
	resp, err := s.getInitialDataOnce(ctx)
	if err != nil && isTransientConnErr(err) && ctx.Err() == nil {
		return s.getInitialDataOnce(ctx)
	}
	return resp, err
}

func (s *dataService) getInitialDataOnce(ctx context.Context) (*domain.DataResponse, error) {
	qCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		vendedores          []domain.Vendedor
		clientesPorVendedor map[string][]domain.Cliente
		productos           []domain.Producto
		eventCfg            domain.EventConfig
		firstErr            error
		errOnce             sync.Once
		wg                  sync.WaitGroup
	)
	setErr := func(err error) {
		if err != nil {
			errOnce.Do(func() {
				firstErr = err
				cancel()
			})
		}
	}

	wg.Add(3)
	go func() {
		defer wg.Done()
		if cached, ok := s.cache.GetVendors(); ok {
			vendedores = cached
			return
		}
		v, err := s.vendorRepo.List(qCtx)
		if err != nil {
			setErr(fmt.Errorf("listing vendors: %w", err))
			return
		}
		s.cache.SetVendors(v)
		vendedores = v
	}()
	go func() {
		defer wg.Done()
		c, err := s.customerRepo.GetByVendor(qCtx)
		if err != nil {
			setErr(fmt.Errorf("listing customers by vendor: %w", err))
			return
		}
		clientesPorVendedor = c
	}()
	go func() {
		defer wg.Done()
		if cached, ok := s.cache.GetProducts(); ok {
			productos = cached
			return
		}
		p, err := s.productRepo.ListActive(qCtx)
		if err != nil {
			setErr(fmt.Errorf("listing products: %w", err))
			return
		}
		s.cache.SetProducts(p)
		productos = p
	}()

	if s.configRepo != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if cached, ok := s.cache.GetConfig(); ok {
				eventCfg = cached
				return
			}
			cfg, err := s.configRepo.GetEventConfig(qCtx)
			if err != nil {
				setErr(fmt.Errorf("getting event config: %w", err))
				return
			}
			s.cache.SetConfig(cfg)
			eventCfg = cfg
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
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
		return domain.EventConfig{
			VentasHabilitadas:       true,
			EdicionVentasHabilitada: true,
			DonacionesHabilitadas:   true,
		}, nil
	}
	if cached, ok := s.cache.GetConfig(); ok {
		return cached, nil
	}
	cfg, err := s.configRepo.GetEventConfig(ctx)
	if err != nil {
		return domain.EventConfig{}, err
	}
	s.cache.SetConfig(cfg)
	return cfg, nil
}

func (s *dataService) UpdateEventConfig(ctx context.Context, req *domain.UpdateEventConfigRequest) (domain.EventConfig, error) {
	current, err := s.GetEventConfig(ctx)
	if err != nil {
		return domain.EventConfig{}, fmt.Errorf("loading current event config: %w", err)
	}

	if req.FechaEntrega != nil {
		current.FechaEntrega = *req.FechaEntrega
	}
	if req.LugarRetiro != nil {
		current.LugarRetiro = *req.LugarRetiro
	}
	if req.VentasHabilitadas != nil {
		current.VentasHabilitadas = *req.VentasHabilitadas
	}
	if req.EdicionVentasHabilitada != nil {
		current.EdicionVentasHabilitada = *req.EdicionVentasHabilitada
	}
	if req.DonacionesHabilitadas != nil {
		current.DonacionesHabilitadas = *req.DonacionesHabilitadas
	}
	if req.MensajeCierre != nil {
		current.MensajeCierre = *req.MensajeCierre
	}

	err = s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.configRepo.SaveEventConfig(txCtx, current)
	})
	if err != nil {
		return domain.EventConfig{}, fmt.Errorf("saving event config: %w", err)
	}
	s.cache.SetConfig(current)
	return current, nil
}

// ClearDatabase removes operational data atomically inside a transaction while preserving users and audit logs.
func (s *dataService) ClearDatabase(ctx context.Context) error {
	err := s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		return s.adminRepo.ClearOperationalData(txCtx)
	})
	if err == nil {
		s.cache.InvalidateAll()
	}
	return err
}
