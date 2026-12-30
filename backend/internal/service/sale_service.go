package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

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

func (s *saleService) priceSaleItems(ctx context.Context, items []domain.ProductItem) ([]domain.ProductItem, float64, error) {
	pricedItems := make([]domain.ProductItem, len(items))
	total := 0.0
	for i, item := range items {
		unitPrice, err := s.productRepo.GetActivePrice(ctx, item.ProductID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, 0, fmt.Errorf("%w: producto %d no encontrado o inactivo", domain.ErrValidation, item.ProductID)
			}
			return nil, 0, fmt.Errorf("fetching product %d price: %w", item.ProductID, err)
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
	return pricedItems, total, nil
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
		pricedItems, total, err := s.priceSaleItems(txCtx, req.Items)
		if err != nil {
			return err
		}

		clienteID, err := s.upsertCustomer(txCtx, vendedorID, req.Cliente, int(req.TelefonoCliente))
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

func (s *saleService) applySaleItemUpdates(ctx context.Context, ventaID int, items []domain.UpdateSaleItem) error {
	for _, item := range items {
		unitPrice, err := s.productRepo.GetActivePrice(ctx, item.ProductoID)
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
			if err := s.saleRepo.InsertSaleDetail(ctx, ventaID, newItem); err != nil {
				return fmt.Errorf("inserting new sale detail: %w", err)
			}
			continue
		}
		if err := s.saleRepo.UpdateSaleDetail(ctx, ventaID, *item.DetalleID, item.Cantidad, subtotal); err != nil {
			return fmt.Errorf("updating sale detail %d: %w", *item.DetalleID, err)
		}
	}
	return nil
}

func (s *saleService) updateSaleCustomer(ctx context.Context, ventaID int, req *domain.UpdateSaleRequest) error {
	if req.Cliente == nil {
		return nil
	}
	saleVendorID := 0
	if req.VendedorID != nil && *req.VendedorID > 0 {
		saleVendorID = *req.VendedorID
	} else {
		var err error
		saleVendorID, err = s.saleRepo.GetVendorIDBySaleID(ctx, ventaID)
		if err != nil {
			return err
		}
	}
	phoneVal := 0
	if req.TelefonoCliente != nil {
		phoneVal = int(*req.TelefonoCliente)
	}
	clienteID, err := s.upsertCustomer(ctx, saleVendorID, *req.Cliente, phoneVal)
	if err != nil {
		return err
	}
	if err := s.saleRepo.UpdateSaleCustomer(ctx, ventaID, clienteID); err != nil {
		return fmt.Errorf("assigning customer to sale: %w", err)
	}
	return nil
}

func (s *saleService) verifySaleOwnership(ctx context.Context, ventaID int, vendedorID *int) error {
	if vendedorID == nil {
		return nil
	}
	belongs, err := s.saleRepo.BelongsToVendor(ctx, ventaID, *vendedorID)
	if err != nil {
		return err
	}
	if !belongs {
		return domain.ErrForbidden
	}
	return nil
}

// UpdateSale updates header, scoped items, recalculated total, and optional customer within one transaction.
func (s *saleService) UpdateSale(ctx context.Context, ventaID int, req *domain.UpdateSaleRequest) error {
	return s.txManager.WithTx(ctx, func(txCtx context.Context) error {
		if err := s.verifySaleOwnership(txCtx, ventaID, req.VendedorID); err != nil {
			return err
		}

		if err := s.saleRepo.UpdateSaleHeader(txCtx, ventaID, req.Estado, req.PaymentMethod, req.TipoEntrega, req.Version); err != nil {
			return err
		}

		if len(req.ProductosEliminar) > 0 {
			if err := s.saleRepo.DeleteSaleDetails(txCtx, ventaID, req.ProductosEliminar); err != nil {
				return fmt.Errorf("deleting sale details: %w", err)
			}
		}

		if err := s.applySaleItemUpdates(txCtx, ventaID, req.Productos); err != nil {
			return err
		}

		if _, err := s.saleRepo.RecalculateSaleTotal(txCtx, ventaID); err != nil {
			return fmt.Errorf("recalculating sale total: %w", err)
		}

		return s.updateSaleCustomer(txCtx, ventaID, req)
	})
}

func (s *saleService) upsertCustomer(ctx context.Context, vendedorID int, name string, phone int) (int, error) {
	var telPtr *int
	if phone > 0 {
		p := phone
		telPtr = &p
	}

	id, found, err := s.customerRepo.GetByVendorNameAndPhone(ctx, vendedorID, name, phone)
	if err != nil {
		return 0, fmt.Errorf("looking up customer: %w", err)
	}
	if found {
		return id, nil
	}

	newID, err := s.customerRepo.Create(ctx, vendedorID, name, telPtr)
	if err != nil {
		return 0, fmt.Errorf("creating customer: %w", err)
	}
	return newID, nil
}

func (s *saleService) GetStatistics(ctx context.Context, limit, offset int) (map[string]interface{}, error) {
	res, err := s.getStatisticsOnce(ctx, limit, offset)
	if err != nil && isTransientConnErr(err) && ctx.Err() == nil {
		return s.getStatisticsOnce(ctx, limit, offset)
	}
	return res, err
}

func (s *saleService) getStatisticsOnce(ctx context.Context, limit, offset int) (map[string]interface{}, error) {
	qCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		resumen    map[string]interface{}
		donSummary domain.DonationSummary
		vendedores []map[string]interface{}
		ventas     []domain.VentaStats
		firstErr   error
		errOnce    sync.Once
		wg         sync.WaitGroup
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
		r, err := s.saleRepo.GetSummary(qCtx)
		setErr(wrapErr("getting summary", err))
		resumen = r
	}()
	go func() {
		defer wg.Done()
		v, err := s.saleRepo.GetVendorsWithStats(qCtx)
		setErr(wrapErr("getting vendors stats", err))
		vendedores = v
	}()
	go func() {
		defer wg.Done()
		v, err := s.saleRepo.GetAllSales(qCtx, false, limit, offset, 0)
		setErr(wrapErr("getting sales list", err))
		ventas = v
	}()

	if s.donationRepo != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ds, err := s.donationRepo.GetSummary(qCtx)
			if err != nil {
				setErr(fmt.Errorf("getting donations summary: %w", err))
				return
			}
			donSummary = ds
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	if s.donationRepo != nil && resumen != nil {
		resumen["donaciones_cantidad"] = donSummary.Count
		resumen["donaciones_efectivo"] = donSummary.Efectivo
		resumen["donaciones_transferencia"] = donSummary.Transferencia
		resumen["donaciones_total"] = donSummary.Total

		// Donations add to total collected revenue while keeping sales cash/transfer totals separate.
		if tot, ok := resumen["total_cobrado"].(float64); ok {
			resumen["total_cobrado"] = tot + donSummary.Total
		}
	}

	return map[string]interface{}{
		"resumen":    resumen,
		"vendedores": vendedores,
		"ventas":     ventas,
	}, nil
}

func (s *saleService) GetSaleByID(ctx context.Context, ventaID, vendedorID int) (*domain.VentaStats, error) {
	if vendedorID > 0 {
		owns, err := s.saleRepo.BelongsToVendor(ctx, ventaID, vendedorID)
		if err != nil {
			return nil, err
		}
		if !owns {
			return nil, fmt.Errorf("%w: esta venta pertenece a otro vendedor", domain.ErrForbidden)
		}
	}
	return s.saleRepo.GetSaleByID(ctx, ventaID)
}

func filterAndPaginateByCustomer(sales []domain.VentaStats, cliente string, limit, offset int) []domain.VentaStats {
	normQ := normalizeSearch(cliente)
	if normQ == "" {
		return sales
	}
	cleanQ := strings.TrimPrefix(normQ, "#")
	matched := make([]domain.VentaStats, 0, len(sales))
	for _, v := range sales {
		phoneStr := ""
		if v.TelefonoCliente != nil && *v.TelefonoCliente > 0 {
			phoneStr = strconv.Itoa(*v.TelefonoCliente)
		}
		if strings.Contains(normalizeSearch(v.Cliente), normQ) ||
			(phoneStr != "" && strings.Contains(phoneStr, cleanQ)) ||
			strconv.Itoa(v.ID) == cleanQ {
			matched = append(matched, v)
		}
	}
	if offset >= len(matched) {
		return []domain.VentaStats{}
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	return matched[offset:end]
}

func (s *saleService) GetAllSales(ctx context.Context, limit, offset int, vendedor, cliente string) ([]domain.VentaStats, error) {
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

	if strings.TrimSpace(cliente) != "" {
		all, err := s.saleRepo.GetAllSales(ctx, true, 1000, 0, vendedorID)
		if err != nil {
			return nil, err
		}
		return filterAndPaginateByCustomer(all, cliente, limit, offset), nil
	}

	return s.saleRepo.GetAllSales(ctx, true, limit, offset, vendedorID)
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	"Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u", "Ü", "u", "Ñ", "n",
)

func normalizeSearch(s string) string {
	return strings.ToLower(strings.TrimSpace(accentReplacer.Replace(s)))
}

func wrapErr(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", op, err)
}

func tallyDeliverySummary(v domain.VentaStats, summary *domain.DeliveriesSummary) {
	switch v.Estado {
	case "entregada":
		summary.Entregadas++
	case "pagada":
		summary.PagadasPorEntregar++
		summary.PendientesEntrega++
	default:
		summary.SinPagar++
		summary.PendientesEntrega++
	}
}

func matchesDeliveryStatus(estado, normEstado string) bool {
	switch normEstado {
	case "pendientes":
		return estado != "entregada"
	case "sin_pagar":
		return estado == "sin_pagar" || estado == ""
	case "pagada":
		return estado == "pagada"
	case "entregada":
		return estado == "entregada"
	default:
		return true
	}
}

func matchesDeliveryType(tipoEntrega, normEntrega string) bool {
	if normEntrega == "retiro" {
		return tipoEntrega == "retiro"
	}
	if normEntrega == "delivery" || normEntrega == "envio" {
		return tipoEntrega == "delivery" || tipoEntrega == "envio" || tipoEntrega == ""
	}
	return true
}

func matchesDeliveryQuery(v domain.VentaStats, normQ string) bool {
	if normQ == "" {
		return true
	}
	phoneStr := ""
	if v.TelefonoCliente != nil && *v.TelefonoCliente > 0 {
		phoneStr = strconv.Itoa(*v.TelefonoCliente)
	}
	cleanQ := strings.TrimPrefix(normQ, "#")
	return strings.Contains(normalizeSearch(v.Cliente), normQ) ||
		strings.Contains(normalizeSearch(v.Vendedor), normQ) ||
		(phoneStr != "" && strings.Contains(phoneStr, cleanQ)) ||
		strconv.Itoa(v.ID) == cleanQ
}

// GetDeliveries returns non-cancelled sales filtered by vendor/customer/phone/id, status, and delivery type.
func (s *saleService) GetDeliveries(ctx context.Context, query, estado, tipoEntrega string) (*domain.DeliveriesResponse, error) {
	allSales, err := s.saleRepo.GetAllSales(ctx, false, 1000, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("getting deliveries sales: %w", err)
	}

	summary := domain.DeliveriesSummary{Total: len(allSales)}
	normQ := normalizeSearch(query)
	normEstado := strings.ToLower(strings.TrimSpace(estado))
	normEntrega := strings.ToLower(strings.TrimSpace(tipoEntrega))

	filtered := make([]domain.VentaStats, 0, len(allSales))
	for _, v := range allSales {
		tallyDeliverySummary(v, &summary)
		if !matchesDeliveryStatus(v.Estado, normEstado) {
			continue
		}
		if !matchesDeliveryType(v.TipoEntrega, normEntrega) {
			continue
		}
		if !matchesDeliveryQuery(v, normQ) {
			continue
		}
		filtered = append(filtered, v)
	}

	return &domain.DeliveriesResponse{
		Resumen: summary,
		Ventas:  filtered,
	}, nil
}

// GetVendorDashboard returns scoped metrics, paginated sales (optionally filtered by customer across all pages), and customers for a single vendor.
func (s *saleService) GetVendorDashboard(ctx context.Context, vendedorID, limit, offset int, cliente string) (*domain.VendorDashboardResponse, error) {
	vendedor, err := s.vendorRepo.GetByID(ctx, vendedorID)
	if err != nil {
		return nil, err
	}

	resumen, err := s.saleRepo.GetVendorSummary(ctx, vendedorID)
	if err != nil {
		return nil, fmt.Errorf("getting vendor summary: %w", err)
	}

	var ventas []domain.VentaStats
	if strings.TrimSpace(cliente) != "" {
		all, err := s.saleRepo.GetAllSales(ctx, true, 1000, 0, vendedorID)
		if err != nil {
			return nil, fmt.Errorf("getting vendor sales: %w", err)
		}
		ventas = filterAndPaginateByCustomer(all, cliente, limit, offset)
	} else {
		ventas, err = s.saleRepo.GetAllSales(ctx, true, limit, offset, vendedorID)
		if err != nil {
			return nil, fmt.Errorf("getting vendor sales: %w", err)
		}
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
