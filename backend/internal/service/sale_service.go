package service

import (
	"context"
	"errors"
	"fmt"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/repository"
)

type saleService struct {
	txManager    repository.TxManager
	saleRepo     repository.SaleRepository
	productRepo  repository.ProductRepository
	vendorRepo   repository.VendorRepository
	customerRepo repository.CustomerRepository
	donationRepo repository.DonationRepository
}

// NewSaleService constructs a SaleService with injected repositories and transaction manager.
func NewSaleService(
	txManager repository.TxManager,
	saleRepo repository.SaleRepository,
	productRepo repository.ProductRepository,
	vendorRepo repository.VendorRepository,
	customerRepo repository.CustomerRepository,
	donationRepo repository.DonationRepository,
) SaleService {
	return &saleService{
		txManager:    txManager,
		saleRepo:     saleRepo,
		productRepo:  productRepo,
		vendorRepo:   vendorRepo,
		customerRepo: customerRepo,
		donationRepo: donationRepo,
	}
}

// CreateSale validates business references, computes authoritative server-side prices, and persists atomically.
func (s *saleService) CreateSale(ctx context.Context, req *domain.CreateSaleRequest) (int, error) {
	vendedorID, err := s.vendorRepo.GetIDByName(ctx, req.Vendedor)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return 0, fmt.Errorf("%w: vendedor no encontrado", domain.ErrValidation)
		}
		return 0, fmt.Errorf("looking up vendor: %w", err)
	}

	var createdSaleID int
	err = s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		// Calculate authoritative prices from persisted active products (prevents client price tampering).
		pricedItems := make([]domain.ProductItem, len(req.Items))
		total := 0.0
		for i, item := range req.Items {
			unitPrice, err := s.productRepo.GetActivePrice(txCtx, item.ProductID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("%w: producto %d no encontrado o inactivo", domain.ErrValidation, item.ProductID)
				}
				return fmt.Errorf("fetching product %d price: %w", item.ProductID, err)
			}
			subtotal := unitPrice * float64(item.Cantidad)
			pricedItems[i] = domain.ProductItem{
				Tipo:      item.Tipo,
				ProductID: item.ProductID,
				Cantidad:  item.Cantidad,
				Precio:    unitPrice,
				Total:     subtotal,
			}
			total += subtotal
		}

		clienteID, err := s.upsertCustomer(txCtx, req.Cliente, int(req.TelefonoCliente), true)
		if err != nil {
			return err
		}

		saleID, err := s.saleRepo.InsertSale(txCtx, &clienteID, vendedorID, total, req.PaymentMethod, req.Estado, req.TipoEntrega)
		if err != nil {
			return fmt.Errorf("inserting sale: %w", err)
		}

		for _, item := range pricedItems {
			if err := s.saleRepo.InsertSaleDetail(txCtx, saleID, item); err != nil {
				return fmt.Errorf("inserting sale detail: %w", err)
			}
		}

		createdSaleID = saleID
		return nil
	})
	if err != nil {
		return 0, err
	}
	return createdSaleID, nil
}

// UpdateSale updates header, scoped items, recalculated total, and optional customer within one transaction.
func (s *saleService) UpdateSale(ctx context.Context, ventaID int, req *domain.UpdateSaleRequest) error {
	return s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if req.VendedorID != nil {
			belongs, err := s.saleRepo.BelongsToVendor(txCtx, ventaID, *req.VendedorID)
			if err != nil {
				return err
			}
			if !belongs {
				return domain.ErrForbidden
			}
		}

		if err := s.saleRepo.UpdateSaleHeader(txCtx, ventaID, req.Estado, req.PaymentMethod, req.TipoEntrega); err != nil {
			return err
		}

		if len(req.ProductosEliminar) > 0 {
			if err := s.saleRepo.DeleteSaleDetails(txCtx, ventaID, req.ProductosEliminar); err != nil {
				return fmt.Errorf("deleting sale details: %w", err)
			}
		}

		for _, item := range req.Productos {
			unitPrice, err := s.productRepo.GetActivePrice(txCtx, item.ProductoID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("%w: producto %d no encontrado o inactivo", domain.ErrValidation, item.ProductoID)
				}
				return fmt.Errorf("fetching product %d price: %w", item.ProductoID, err)
			}
			subtotal := unitPrice * float64(item.Cantidad)
			if item.DetalleID == nil {
				newItem := domain.ProductItem{
					ProductID: item.ProductoID,
					Cantidad:  item.Cantidad,
					Precio:    unitPrice,
					Total:     subtotal,
				}
				if err := s.saleRepo.InsertSaleDetail(txCtx, ventaID, newItem); err != nil {
					return fmt.Errorf("inserting new sale detail: %w", err)
				}
			} else {
				if err := s.saleRepo.UpdateSaleDetail(txCtx, ventaID, *item.DetalleID, item.Cantidad, subtotal); err != nil {
					return fmt.Errorf("updating sale detail %d: %w", *item.DetalleID, err)
				}
			}
		}

		if _, err := s.saleRepo.RecalculateSaleTotal(txCtx, ventaID); err != nil {
			return fmt.Errorf("recalculating sale total: %w", err)
		}

		if req.Cliente != nil {
			phoneSent := req.TelefonoCliente != nil
			phoneVal := 0
			if phoneSent {
				phoneVal = int(*req.TelefonoCliente)
			}
			clienteID, err := s.upsertCustomer(txCtx, *req.Cliente, phoneVal, phoneSent)
			if err != nil {
				return err
			}
			if err := s.saleRepo.UpdateSaleCustomer(txCtx, ventaID, clienteID); err != nil {
				return fmt.Errorf("assigning customer to sale: %w", err)
			}
		}

		return nil
	})
}

func (s *saleService) upsertCustomer(ctx context.Context, name string, phone int, phoneSent bool) (int, error) {
	var telPtr *int
	if phone != 0 {
		p := phone
		telPtr = &p
	}

	id, existingPhone, found, err := s.customerRepo.GetByName(ctx, name)
	if err != nil {
		return 0, fmt.Errorf("looking up customer: %w", err)
	}
	if found {
		if phoneSent && phone != existingPhone {
			if err := s.customerRepo.UpdatePhone(ctx, id, telPtr); err != nil {
				return 0, fmt.Errorf("updating customer phone: %w", err)
			}
		}
		return id, nil
	}

	newID, err := s.customerRepo.Create(ctx, name, telPtr)
	if err != nil {
		return 0, fmt.Errorf("creating customer: %w", err)
	}
	return newID, nil
}

func (s *saleService) GetStatistics(ctx context.Context, limit, offset int) (map[string]interface{}, error) {
	resumen, err := s.saleRepo.GetSummary(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting summary: %w", err)
	}

	if s.donationRepo != nil {
		donSummary, err := s.donationRepo.GetSummary(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting donations summary: %w", err)
		}
		resumen["donaciones_cantidad"] = donSummary.Count
		resumen["donaciones_efectivo"] = donSummary.Efectivo
		resumen["donaciones_transferencia"] = donSummary.Transferencia
		resumen["donaciones_total"] = donSummary.Total

		// Donations count toward total collected revenue without skewing product/vendor counts.
		if ef, ok := resumen["efectivo_cobrado"].(float64); ok {
			resumen["efectivo_cobrado"] = ef + donSummary.Efectivo
		}
		if tr, ok := resumen["transferencia_cobrada"].(float64); ok {
			resumen["transferencia_cobrada"] = tr + donSummary.Transferencia
		}
		if tot, ok := resumen["total_cobrado"].(float64); ok {
			resumen["total_cobrado"] = tot + donSummary.Total
		}
	}

	vendedores, err := s.saleRepo.GetVendorsWithStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("getting vendors stats: %w", err)
	}

	ventas, err := s.saleRepo.GetAllSales(ctx, false, limit, offset, 0)
	if err != nil {
		return nil, fmt.Errorf("getting sales list: %w", err)
	}

	return map[string]interface{}{
		"resumen":    resumen,
		"vendedores": vendedores,
		"ventas":     ventas,
	}, nil
}

func (s *saleService) GetAllSales(ctx context.Context, limit, offset int, vendedor string) ([]domain.VentaStats, error) {
	vendedorID := 0
	if vendedor != "" {
		id, err := s.vendorRepo.GetIDByName(ctx, vendedor)
		if err == nil {
			vendedorID = id
		} else if errors.Is(err, domain.ErrNotFound) {
			return []domain.VentaStats{}, nil
		} else {
			return nil, fmt.Errorf("looking up vendor filter: %w", err)
		}
	}

	return s.saleRepo.GetAllSales(ctx, true, limit, offset, vendedorID)
}

// GetVendorDashboard returns scoped metrics, paginated sales, and customers for a single vendor.
func (s *saleService) GetVendorDashboard(ctx context.Context, vendedorID, limit, offset int) (*domain.VendorDashboardResponse, error) {
	vendedor, err := s.vendorRepo.GetByID(ctx, vendedorID)
	if err != nil {
		return nil, err
	}

	resumen, err := s.saleRepo.GetVendorSummary(ctx, vendedorID)
	if err != nil {
		return nil, fmt.Errorf("getting vendor summary: %w", err)
	}

	ventas, err := s.saleRepo.GetAllSales(ctx, true, limit, offset, vendedorID)
	if err != nil {
		return nil, fmt.Errorf("getting vendor sales: %w", err)
	}
	if ventas == nil {
		ventas = []domain.VentaStats{}
	}

	clientes, err := s.customerRepo.GetByVendorID(ctx, vendedorID)
	if err != nil {
		return nil, fmt.Errorf("getting vendor customers: %w", err)
	}
	if clientes == nil {
		clientes = []domain.Cliente{}
	}

	return &domain.VendorDashboardResponse{
		Vendedor: *vendedor,
		Resumen:  *resumen,
		Ventas:   ventas,
		Clientes: clientes,
	}, nil
}
