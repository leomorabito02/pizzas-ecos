package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

// PostgresSaleRepository implements SaleRepository backed by PostgreSQL.
type PostgresSaleRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresSaleRepository constructs a PostgresSaleRepository.
func NewPostgresSaleRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresSaleRepository {
	return &PostgresSaleRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresSaleRepository) InsertSale(ctx context.Context, clienteID *int, vendedorID int, total float64, paymentMethod, estado, tipoEntrega string) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var id int64
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		INSERT INTO ventas (cliente_id, vendedor_id, total, payment_method, estado, tipo_entrega)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, clienteID, vendedorID, total, paymentMethod, estado, tipoEntrega).Scan(&id)
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

func (r *PostgresSaleRepository) InsertSaleDetail(ctx context.Context, ventaID int, item domain.ProductItem) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	_, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		INSERT INTO detalle_ventas (venta_id, producto_id, cantidad, precio_unitario, subtotal)
		VALUES ($1, $2, $3, $4, $5)
	`, ventaID, item.ProductID, item.Cantidad, item.Precio, item.Total)
	return err
}

func (r *PostgresSaleRepository) UpdateSaleHeader(ctx context.Context, ventaID int, estado, paymentMethod, tipoEntrega string, expectedVersion *int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	var res sql.Result
	var err error

	if expectedVersion != nil && *expectedVersion > 0 {
		res, err = ex.ExecContext(qCtx, `
			UPDATE ventas
			SET estado = $1, payment_method = $2, tipo_entrega = $3,
			    version = COALESCE(version, 1) + 1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $4 AND COALESCE(version, 1) = $5
		`, estado, paymentMethod, tipoEntrega, ventaID, *expectedVersion)
	} else {
		res, err = ex.ExecContext(qCtx, `
			UPDATE ventas
			SET estado = $1, payment_method = $2, tipo_entrega = $3,
			    version = COALESCE(version, 1) + 1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $4
		`, estado, paymentMethod, tipoEntrega, ventaID)
	}
	if isUndefinedColumn(err) {
		res, err = ex.ExecContext(qCtx, `
			UPDATE ventas SET estado = $1, payment_method = $2, tipo_entrega = $3 WHERE id = $4
		`, estado, paymentMethod, tipoEntrega, ventaID)
	}
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		if expectedVersion != nil && *expectedVersion > 0 {
			var exists bool
			if checkErr := ex.QueryRowContext(qCtx, `SELECT EXISTS(SELECT 1 FROM ventas WHERE id = $1)`, ventaID).Scan(&exists); checkErr == nil && exists {
				return fmt.Errorf("%w: la venta fue modificada por otro usuario; actualizá y volvé a intentar", domain.ErrConflict)
			}
		}
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresSaleRepository) UpdateSaleCustomer(ctx context.Context, ventaID, clienteID int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	_, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		UPDATE ventas SET cliente_id = $1 WHERE id = $2
	`, clienteID, ventaID)
	return err
}

// DeleteSaleDetails removes line items scoped strictly to ventaID (prevents cross-sale IDOR).
func (r *PostgresSaleRepository) DeleteSaleDetails(ctx context.Context, ventaID int, detailIDs []int) error {
	if len(detailIDs) == 0 {
		return nil
	}
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	_, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		DELETE FROM detalle_ventas WHERE venta_id = $1 AND id = ANY($2)
	`, ventaID, pq.Array(detailIDs))
	return err
}

// UpdateSaleDetail updates a line item scoped strictly to ventaID (prevents cross-sale IDOR).
func (r *PostgresSaleRepository) UpdateSaleDetail(ctx context.Context, ventaID, detailID, cantidad int, subtotal float64) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		UPDATE detalle_ventas SET cantidad = $1, subtotal = $2 WHERE id = $3 AND venta_id = $4
	`, cantidad, subtotal, detailID, ventaID)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresSaleRepository) RecalculateSaleTotal(ctx context.Context, ventaID int) (float64, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	var newTotal float64
	if err := ex.QueryRowContext(qCtx, `
		SELECT COALESCE(SUM(subtotal), 0) FROM detalle_ventas WHERE venta_id = $1
	`, ventaID).Scan(&newTotal); err != nil {
		return 0, err
	}

	if _, err := ex.ExecContext(qCtx, `UPDATE ventas SET total = $1 WHERE id = $2`, newTotal, ventaID); err != nil {
		return 0, err
	}
	return newTotal, nil
}

func (r *PostgresSaleRepository) decryptCustomerInfo(encCliente string, encTelefono sql.NullString) (string, *int) {
	cliente := encCliente
	if decCliente, err := r.crypto.Decrypt(encCliente); err == nil {
		cliente = decCliente
	}
	var telPtr *int
	if encTelefono.Valid && encTelefono.String != "" {
		if decTel, err := r.crypto.Decrypt(encTelefono.String); err == nil {
			var tel int
			_, _ = fmt.Sscanf(decTel, "%d", &tel)
			telPtr = &tel
		}
	}
	return cliente, telPtr
}

func attachItemsToSales(ctx context.Context, ex DBTX, ventaOrder []int, ventasMap map[int]*domain.VentaStats) error {
	if len(ventaOrder) == 0 {
		return nil
	}
	itemRows, err := ex.QueryContext(ctx, `
		SELECT dv.venta_id, dv.id, dv.producto_id, dv.cantidad, p.tipo_pizza, p.precio
		FROM detalle_ventas dv
		JOIN productos p ON dv.producto_id = p.id
		WHERE dv.venta_id = ANY($1)
		ORDER BY dv.venta_id, dv.id
	`, pq.Array(ventaOrder))
	if err != nil {
		return err
	}
	defer func() { _ = itemRows.Close() }()

	for itemRows.Next() {
		var ventaID int
		var item domain.ProductItem
		if err := itemRows.Scan(&ventaID, &item.DetalleID, &item.ProductID, &item.Cantidad, &item.Tipo, &item.Precio); err != nil {
			return err
		}
		item.Total = float64(item.Cantidad) * item.Precio
		if venta, ok := ventasMap[ventaID]; ok {
			venta.Items = append(venta.Items, item)
		}
	}
	return itemRows.Err()
}

func (r *PostgresSaleRepository) GetAllSales(ctx context.Context, includeCancelled bool, limit, offset, vendedorID int) ([]domain.VentaStats, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)

	rows, err := ex.QueryContext(qCtx, `
		SELECT v.id, ve.nombre, COALESCE(c.nombre, 'Sin cliente'),
		       c.telefono, v.total, v.payment_method, v.estado, v.tipo_entrega, COALESCE(v.version, 1), v.created_at
		FROM ventas v
		JOIN vendedores ve ON v.vendedor_id = ve.id
		LEFT JOIN clientes c ON v.cliente_id = c.id
		WHERE ($1 OR v.estado != 'cancelada')
		  AND ($2 = 0 OR v.vendedor_id = $2)
		ORDER BY v.created_at DESC
		LIMIT $3 OFFSET $4
	`, includeCancelled, vendedorID, limit, offset)
	if isUndefinedColumn(err) {
		rows, err = ex.QueryContext(qCtx, `
			SELECT v.id, ve.nombre, COALESCE(c.nombre, 'Sin cliente'),
			       c.telefono, v.total, v.payment_method, v.estado, v.tipo_entrega, 1, v.created_at
			FROM ventas v
			JOIN vendedores ve ON v.vendedor_id = ve.id
			LEFT JOIN clientes c ON v.cliente_id = c.id
			WHERE ($1 OR v.estado != 'cancelada')
			  AND ($2 = 0 OR v.vendedor_id = $2)
			ORDER BY v.created_at DESC
			LIMIT $3 OFFSET $4
		`, includeCancelled, vendedorID, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	ventaOrder := make([]int, 0, limit)
	ventasMap := make(map[int]*domain.VentaStats, limit)

	for rows.Next() {
		v := &domain.VentaStats{Items: []domain.ProductItem{}}
		var encVendedor, encCliente string
		var encTelefono sql.NullString
		if err := rows.Scan(&v.ID, &encVendedor, &encCliente, &encTelefono, &v.Total, &v.PaymentMethod, &v.Estado, &v.TipoEntrega, &v.Version, &v.CreatedAt); err != nil {
			return nil, err
		}

		vendedor, err := r.crypto.Decrypt(encVendedor)
		if err != nil {
			return nil, fmt.Errorf("decrypting vendor for sale %d: %w", v.ID, err)
		}
		v.Vendedor = vendedor
		v.Cliente, v.TelefonoCliente = r.decryptCustomerInfo(encCliente, encTelefono)

		ventaOrder = append(ventaOrder, v.ID)
		ventasMap[v.ID] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := attachItemsToSales(qCtx, ex, ventaOrder, ventasMap); err != nil {
		return nil, err
	}

	result := make([]domain.VentaStats, 0, len(ventaOrder))
	for _, id := range ventaOrder {
		if vptr, ok := ventasMap[id]; ok {
			result = append(result, *vptr)
		}
	}
	return result, nil
}

// GetSaleByID fetches a single sale by primary key along with its decrypted customer info and line items.
func (r *PostgresSaleRepository) GetSaleByID(ctx context.Context, ventaID int) (*domain.VentaStats, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	v := &domain.VentaStats{Items: []domain.ProductItem{}}
	var encVendedor, encCliente string
	var encTelefono sql.NullString

	err := ex.QueryRowContext(qCtx, `
		SELECT v.id, ve.nombre, COALESCE(c.nombre, ''), c.telefono, v.total,
		       v.payment_method, v.estado, v.tipo_entrega, COALESCE(v.version, 1), v.created_at
		FROM ventas v
		JOIN vendedores ve ON v.vendedor_id = ve.id
		LEFT JOIN clientes c ON v.cliente_id = c.id
		WHERE v.id = $1
	`, ventaID).Scan(
		&v.ID, &encVendedor, &encCliente, &encTelefono,
		&v.Total, &v.PaymentMethod, &v.Estado, &v.TipoEntrega, &v.Version, &v.CreatedAt,
	)
	if isUndefinedColumn(err) {
		err = ex.QueryRowContext(qCtx, `
			SELECT v.id, ve.nombre, COALESCE(c.nombre, ''), c.telefono, v.total,
			       v.payment_method, v.estado, v.tipo_entrega, 1, v.created_at
			FROM ventas v
			JOIN vendedores ve ON v.vendedor_id = ve.id
			LEFT JOIN clientes c ON v.cliente_id = c.id
			WHERE v.id = $1
		`, ventaID).Scan(
			&v.ID, &encVendedor, &encCliente, &encTelefono,
			&v.Total, &v.PaymentMethod, &v.Estado, &v.TipoEntrega, &v.Version, &v.CreatedAt,
		)
	}
	if err != nil {
		return nil, mapNotFound(err)
	}

	vendedor, err := r.crypto.Decrypt(encVendedor)
	if err != nil {
		return nil, fmt.Errorf("decrypting vendor for sale %d: %w", v.ID, err)
	}
	v.Vendedor = vendedor

	if decCliente, err := r.crypto.Decrypt(encCliente); err == nil {
		v.Cliente = decCliente
	} else {
		v.Cliente = encCliente
	}

	if encTelefono.Valid && encTelefono.String != "" {
		if decTel, err := r.crypto.Decrypt(encTelefono.String); err == nil {
			var tel int
			_, _ = fmt.Sscanf(decTel, "%d", &tel)
			v.TelefonoCliente = &tel
		}
	}

	itemRows, err := ex.QueryContext(qCtx, `
		SELECT dv.id, dv.producto_id, dv.cantidad, p.tipo_pizza, p.precio
		FROM detalle_ventas dv
		JOIN productos p ON dv.producto_id = p.id
		WHERE dv.venta_id = $1
		ORDER BY dv.id
	`, ventaID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = itemRows.Close() }()

	for itemRows.Next() {
		var item domain.ProductItem
		if err := itemRows.Scan(&item.DetalleID, &item.ProductID, &item.Cantidad, &item.Tipo, &item.Precio); err != nil {
			return nil, err
		}
		item.Total = float64(item.Cantidad) * item.Precio
		v.Items = append(v.Items, item)
	}
	if err := itemRows.Err(); err != nil {
		return nil, err
	}

	return v, nil
}

func (r *PostgresSaleRepository) GetSummary(ctx context.Context) (map[string]interface{}, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)

	var efectivo, transferencia, pendiente, total float64
	var sinPagar, pagadas, entregadas, totalVentas int
	err := ex.QueryRowContext(qCtx, `
		SELECT
			COALESCE(SUM(CASE WHEN (v.estado='pagada' OR v.estado='entregada') AND v.payment_method='efectivo' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN (v.estado='pagada' OR v.estado='entregada') AND v.payment_method='transferencia' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado='pagada' OR v.estado='entregada' THEN v.total ELSE 0 END), 0),
			COUNT(CASE WHEN v.estado='sin_pagar' THEN 1 END),
			COUNT(CASE WHEN v.estado='pagada' OR v.estado='entregada' THEN 1 END),
			COUNT(CASE WHEN v.estado='entregada' THEN 1 END),
			COUNT(*)
		FROM ventas v
		WHERE v.estado != 'cancelada'
	`).Scan(&efectivo, &transferencia, &pendiente, &total, &sinPagar, &pagadas, &entregadas, &totalVentas)
	if err != nil {
		return nil, err
	}

	var delivery, retiro int
	if err := ex.QueryRowContext(qCtx, `
		SELECT
			COALESCE(COUNT(DISTINCT CASE WHEN v.tipo_entrega IN ('delivery', 'envio') OR (v.tipo_entrega IS NULL OR v.tipo_entrega = '') THEN v.id END), 0),
			COALESCE(COUNT(DISTINCT CASE WHEN v.tipo_entrega='retiro' THEN v.id END), 0)
		FROM ventas v
		WHERE v.estado != 'cancelada'
	`).Scan(&delivery, &retiro); err != nil {
		return nil, err
	}

	productosVendidos := []map[string]interface{}{}
	rows, err := ex.QueryContext(qCtx, `
		SELECT p.tipo_pizza, COALESCE(SUM(dv.cantidad), 0) AS cantidad, p.precio, p.es_combo
		FROM detalle_ventas dv
		JOIN ventas v ON dv.venta_id = v.id
		JOIN productos p ON dv.producto_id = p.id
		WHERE v.estado != 'cancelada'
		GROUP BY p.id, p.tipo_pizza, p.precio, p.es_combo
		ORDER BY cantidad DESC
	`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var nombre string
		var cantidad int
		var precio float64
		var esCombo bool
		if err := rows.Scan(&nombre, &cantidad, &precio, &esCombo); err != nil {
			_ = rows.Close()
			return nil, err
		}
		productosVendidos = append(productosVendidos, map[string]interface{}{
			"nombre":   nombre,
			"cantidad": cantidad,
			"precio":   precio,
			"es_combo": esCombo,
		})
	}
	_ = rows.Close()

	productosDesglosados := []map[string]interface{}{}
	desgloseRows, err := ex.QueryContext(qCtx, `
		SELECT nombre, SUM(cantidad) AS cantidad FROM (
			SELECT p.tipo_pizza AS nombre, SUM(dv.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			WHERE v.estado != 'cancelada' AND p.es_combo = FALSE
			GROUP BY p.id, p.tipo_pizza
			UNION ALL
			SELECT pc.tipo_pizza AS nombre, SUM(dv.cantidad * cp.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			JOIN combo_productos cp ON p.id = cp.combo_id
			JOIN productos pc ON cp.producto_id = pc.id
			WHERE v.estado != 'cancelada' AND p.es_combo = TRUE
			GROUP BY pc.id, pc.tipo_pizza
		) desglose
		GROUP BY nombre
		ORDER BY cantidad DESC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = desgloseRows.Close() }()
	for desgloseRows.Next() {
		var nombre string
		var cantidad int
		if err := desgloseRows.Scan(&nombre, &cantidad); err != nil {
			return nil, err
		}
		productosDesglosados = append(productosDesglosados, map[string]interface{}{
			"nombre":   nombre,
			"cantidad": cantidad,
		})
	}

	return map[string]interface{}{
		"total_delivery":        delivery,
		"total_retiro":          retiro,
		"efectivo_cobrado":      efectivo,
		"transferencia_cobrada": transferencia,
		"pendiente_cobro":       pendiente,
		"total_cobrado":         total,
		"ventas_sin_pagar":      sinPagar,
		"ventas_pagadas":        pagadas,
		"ventas_entregadas":     entregadas,
		"ventas_totales":        totalVentas,
		"productos_vendidos":    productosVendidos,
		"productos_desglosados": productosDesglosados,
	}, nil
}

func (r *PostgresSaleRepository) listVendorsForStats(ctx context.Context, ex DBTX) ([]domain.Vendedor, error) {
	vRows, err := ex.QueryContext(ctx, `SELECT id, nombre FROM vendedores ORDER BY nombre`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = vRows.Close() }()

	var vendedores []domain.Vendedor
	for vRows.Next() {
		var v domain.Vendedor
		var encNombre string
		if err := vRows.Scan(&v.ID, &encNombre); err != nil {
			return nil, err
		}
		dec, err := r.crypto.Decrypt(encNombre)
		if err != nil {
			return nil, fmt.Errorf("decrypting vendor %d: %w", v.ID, err)
		}
		v.Nombre = dec
		vendedores = append(vendedores, v)
	}
	return vendedores, vRows.Err()
}

func populateVendorSalesStats(ctx context.Context, ex DBTX, vendedoresMap map[int]map[string]interface{}) error {
	sRows, err := ex.QueryContext(ctx, `
		SELECT
			ve.id,
			COUNT(DISTINCT v.id),
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' AND v.payment_method='efectivo' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' AND v.payment_method='transferencia' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') AND v.payment_method='efectivo' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') AND v.payment_method='transferencia' THEN v.total ELSE 0 END), 0),
			COALESCE(SUM(v.total), 0)
		FROM vendedores ve
		LEFT JOIN ventas v ON v.vendedor_id = ve.id AND v.estado != 'cancelada'
		GROUP BY ve.id
	`)
	if err != nil {
		return err
	}
	defer func() { _ = sRows.Close() }()

	for sRows.Next() {
		var vID, cantidad int
		var deuda, deudaEf, deudaTr, pagado, pagadoEf, pagadoTr, total float64
		if err := sRows.Scan(&vID, &cantidad, &deuda, &deudaEf, &deudaTr, &pagado, &pagadoEf, &pagadoTr, &total); err != nil {
			return err
		}
		if vm, ok := vendedoresMap[vID]; ok {
			vm["cantidad"] = cantidad
			vm["deuda"] = deuda
			vm["deuda_efectivo"] = deudaEf
			vm["deuda_transferencia"] = deudaTr
			vm["pagado"] = pagado
			vm["pagado_efectivo"] = pagadoEf
			vm["pagado_transferencia"] = pagadoTr
			vm["total"] = total
		}
	}
	return sRows.Err()
}

func populateVendorProducts(ctx context.Context, ex DBTX, vendedoresMap map[int]map[string]interface{}) error {
	pRows, err := ex.QueryContext(ctx, `
		SELECT v.vendedor_id, p.tipo_pizza, SUM(dv.cantidad) AS cantidad, p.es_combo
		FROM detalle_ventas dv
		JOIN ventas v ON dv.venta_id = v.id
		JOIN productos p ON dv.producto_id = p.id
		WHERE v.estado != 'cancelada'
		GROUP BY v.vendedor_id, p.id, p.tipo_pizza, p.es_combo
		ORDER BY cantidad DESC, p.tipo_pizza ASC
	`)
	if err != nil {
		return err
	}
	defer func() { _ = pRows.Close() }()

	for pRows.Next() {
		var vID, cantidad int
		var nombre string
		var esCombo bool
		if err := pRows.Scan(&vID, &nombre, &cantidad, &esCombo); err != nil {
			return err
		}
		if vm, ok := vendedoresMap[vID]; ok {
			prods := vm["productos_vendidos"].([]map[string]interface{})
			prods = append(prods, map[string]interface{}{
				"nombre":   nombre,
				"cantidad": cantidad,
				"es_combo": esCombo,
			})
			vm["productos_vendidos"] = prods
			vm["total_items"] = vm["total_items"].(int) + cantidad
		}
	}
	return pRows.Err()
}

func populateVendorDesglose(ctx context.Context, ex DBTX, vendedoresMap map[int]map[string]interface{}) error {
	desgRows, err := ex.QueryContext(ctx, `
		SELECT vendedor_id, nombre, SUM(cantidad) AS cantidad FROM (
			SELECT v.vendedor_id, p.tipo_pizza AS nombre, SUM(dv.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			WHERE v.estado != 'cancelada' AND p.es_combo = FALSE
			GROUP BY v.vendedor_id, p.id, p.tipo_pizza
			UNION ALL
			SELECT v.vendedor_id, pc.tipo_pizza AS nombre, SUM(dv.cantidad * cp.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			JOIN combo_productos cp ON p.id = cp.combo_id
			JOIN productos pc ON cp.producto_id = pc.id
			WHERE v.estado != 'cancelada' AND p.es_combo = TRUE
			GROUP BY v.vendedor_id, pc.id, pc.tipo_pizza
		) desglose
		GROUP BY vendedor_id, nombre
		ORDER BY cantidad DESC, nombre ASC
	`)
	if err != nil {
		return err
	}
	defer func() { _ = desgRows.Close() }()

	for desgRows.Next() {
		var vID, cantidad int
		var nombre string
		if err := desgRows.Scan(&vID, &nombre, &cantidad); err != nil {
			return err
		}
		if vm, ok := vendedoresMap[vID]; ok {
			desg := vm["productos_desglosados"].([]map[string]interface{})
			desg = append(desg, map[string]interface{}{
				"nombre":   nombre,
				"cantidad": cantidad,
			})
			vm["productos_desglosados"] = desg
		}
	}
	return desgRows.Err()
}

func (r *PostgresSaleRepository) populateVendorDebtors(ctx context.Context, ex DBTX, vendedoresMap map[int]map[string]interface{}) error {
	dRows, err := ex.QueryContext(ctx, `
		SELECT v.vendedor_id, COALESCE(c.nombre, ''), v.payment_method, v.total
		FROM ventas v
		LEFT JOIN clientes c ON v.cliente_id = c.id
		WHERE v.estado = 'sin_pagar'
	`)
	if err != nil {
		return err
	}
	defer func() { _ = dRows.Close() }()

	for dRows.Next() {
		var vID int
		var encCliente, paymentMethod string
		var total float64
		if err := dRows.Scan(&vID, &encCliente, &paymentMethod, &total); err != nil {
			return err
		}
		cliente := r.decryptDebtorName(encCliente)
		if vm, ok := vendedoresMap[vID]; ok {
			deudores := vm["deudores"].([]map[string]interface{})
			deudores = append(deudores, map[string]interface{}{
				"cliente":        cliente,
				"payment_method": paymentMethod,
				"total":          total,
			})
			vm["deudores"] = deudores
		}
	}
	return dRows.Err()
}

func (r *PostgresSaleRepository) decryptDebtorName(encCliente string) string {
	if encCliente == "" {
		return "Sin cliente"
	}
	if dec, err := r.crypto.Decrypt(encCliente); err == nil {
		return dec
	}
	return encCliente
}

func (r *PostgresSaleRepository) GetVendorsWithStats(ctx context.Context) ([]map[string]interface{}, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	vendedores, err := r.listVendorsForStats(qCtx, ex)
	if err != nil {
		return nil, err
	}

	vendedoresMap := make(map[int]map[string]interface{}, len(vendedores))
	for _, v := range vendedores {
		vendedoresMap[v.ID] = map[string]interface{}{
			"nombre":                v.Nombre,
			"cantidad":              0,
			"total_items":           0,
			"deuda":                 0.0,
			"deuda_efectivo":        0.0,
			"deuda_transferencia":   0.0,
			"pagado":                0.0,
			"pagado_efectivo":       0.0,
			"pagado_transferencia":  0.0,
			"total":                 0.0,
			"productos_vendidos":    []map[string]interface{}{},
			"productos_desglosados": []map[string]interface{}{},
			"deudores":              []map[string]interface{}{},
		}
	}

	if err := populateVendorSalesStats(qCtx, ex, vendedoresMap); err != nil {
		return nil, err
	}
	if err := populateVendorProducts(qCtx, ex, vendedoresMap); err != nil {
		return nil, err
	}
	if err := populateVendorDesglose(qCtx, ex, vendedoresMap); err != nil {
		return nil, err
	}
	if err := r.populateVendorDebtors(qCtx, ex, vendedoresMap); err != nil {
		return nil, err
	}

	result := make([]map[string]interface{}, 0, len(vendedores))
	for _, v := range vendedores {
		result = append(result, vendedoresMap[v.ID])
	}
	return result, nil
}

// BelongsToVendor verifies whether a sale belongs to the given vendor ID.
func (r *PostgresSaleRepository) BelongsToVendor(ctx context.Context, ventaID, vendedorID int) (bool, error) {
	ownerID, err := r.GetVendorIDBySaleID(ctx, ventaID)
	if err != nil {
		return false, err
	}
	return ownerID == vendedorID, nil
}

// GetVendorIDBySaleID returns the vendor ID owning a given sale.
func (r *PostgresSaleRepository) GetVendorIDBySaleID(ctx context.Context, ventaID int) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var ownerID int
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT vendedor_id FROM ventas WHERE id = $1
	`, ventaID).Scan(&ownerID)
	if err != nil {
		return 0, mapNotFound(err)
	}
	return ownerID, nil
}

func loadVendorSummaryProducts(ctx context.Context, ex DBTX, vendedorID int, summary *domain.VendorSummary) error {
	pRows, err := ex.QueryContext(ctx, `
		SELECT p.tipo_pizza, COALESCE(SUM(dv.cantidad), 0) AS cantidad
		FROM detalle_ventas dv
		JOIN ventas v ON dv.venta_id = v.id
		JOIN productos p ON dv.producto_id = p.id
		WHERE v.vendedor_id = $1 AND v.estado != 'cancelada'
		GROUP BY p.id, p.tipo_pizza
		ORDER BY cantidad DESC
	`, vendedorID)
	if err != nil {
		return err
	}
	defer func() { _ = pRows.Close() }()

	for pRows.Next() {
		var item domain.VendorProductCount
		if err := pRows.Scan(&item.Nombre, &item.Cantidad); err != nil {
			return err
		}
		summary.TotalItems += item.Cantidad
		summary.ProductosVendidos = append(summary.ProductosVendidos, item)
	}
	return pRows.Err()
}

func loadVendorSummaryDesglose(ctx context.Context, ex DBTX, vendedorID int, summary *domain.VendorSummary) error {
	desgRows, err := ex.QueryContext(ctx, `
		SELECT nombre, SUM(cantidad) AS cantidad FROM (
			SELECT p.tipo_pizza AS nombre, SUM(dv.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			WHERE v.vendedor_id = $1 AND v.estado != 'cancelada' AND p.es_combo = FALSE
			GROUP BY p.id, p.tipo_pizza
			UNION ALL
			SELECT pc.tipo_pizza AS nombre, SUM(dv.cantidad * cp.cantidad) AS cantidad
			FROM detalle_ventas dv
			JOIN productos p ON dv.producto_id = p.id
			JOIN ventas v ON dv.venta_id = v.id
			JOIN combo_productos cp ON p.id = cp.combo_id
			JOIN productos pc ON cp.producto_id = pc.id
			WHERE v.vendedor_id = $1 AND v.estado != 'cancelada' AND p.es_combo = TRUE
			GROUP BY pc.id, pc.tipo_pizza
		) desglose
		GROUP BY nombre
		ORDER BY cantidad DESC, nombre ASC
	`, vendedorID)
	if err != nil {
		return err
	}
	defer func() { _ = desgRows.Close() }()

	for desgRows.Next() {
		var item domain.VendorProductCount
		if err := desgRows.Scan(&item.Nombre, &item.Cantidad); err != nil {
			return err
		}
		summary.ProductosDesglosados = append(summary.ProductosDesglosados, item)
	}
	return desgRows.Err()
}

func (r *PostgresSaleRepository) loadVendorSummaryDebtors(ctx context.Context, ex DBTX, vendedorID int, summary *domain.VendorSummary) error {
	dRows, err := ex.QueryContext(ctx, `
		SELECT v.id, COALESCE(c.nombre, ''), v.payment_method, v.total
		FROM ventas v
		LEFT JOIN clientes c ON v.cliente_id = c.id
		WHERE v.vendedor_id = $1 AND v.estado = 'sin_pagar'
		ORDER BY v.created_at DESC
	`, vendedorID)
	if err != nil {
		return err
	}
	defer func() { _ = dRows.Close() }()

	for dRows.Next() {
		var d domain.VendorDebtor
		var encCliente string
		if err := dRows.Scan(&d.VentaID, &encCliente, &d.PaymentMethod, &d.Total); err != nil {
			return err
		}
		d.Cliente = r.decryptDebtorName(encCliente)
		summary.Deudores = append(summary.Deudores, d)
	}
	return dRows.Err()
}

// GetVendorSummary computes scoped counts, amounts, sold products, and debtors for one vendor.
func (r *PostgresSaleRepository) GetVendorSummary(ctx context.Context, vendedorID int) (*domain.VendorSummary, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	summary := &domain.VendorSummary{
		ProductosVendidos:    []domain.VendorProductCount{},
		ProductosDesglosados: []domain.VendorProductCount{},
		Deudores:             []domain.VendorDebtor{},
	}

	err := ex.QueryRowContext(qCtx, `
		SELECT
			COUNT(*) AS ventas_totales,
			COUNT(CASE WHEN v.estado='sin_pagar' THEN 1 END) AS ventas_sin_pagar,
			COUNT(CASE WHEN v.estado IN ('pagada', 'entregada') THEN 1 END) AS ventas_pagadas,
			COUNT(CASE WHEN v.estado='entregada' THEN 1 END) AS ventas_entregadas,
			COUNT(CASE WHEN v.tipo_entrega IN ('delivery', 'envio') OR v.tipo_entrega IS NULL OR v.tipo_entrega = '' THEN 1 END) AS total_delivery,
			COUNT(CASE WHEN v.tipo_entrega='retiro' THEN 1 END) AS total_retiro,
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' THEN v.total ELSE 0 END), 0) AS deuda,
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' AND v.payment_method='efectivo' THEN v.total ELSE 0 END), 0) AS deuda_efectivo,
			COALESCE(SUM(CASE WHEN v.estado='sin_pagar' AND v.payment_method='transferencia' THEN v.total ELSE 0 END), 0) AS deuda_transferencia,
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') THEN v.total ELSE 0 END), 0) AS pagado,
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') AND v.payment_method='efectivo' THEN v.total ELSE 0 END), 0) AS pagado_efectivo,
			COALESCE(SUM(CASE WHEN v.estado IN ('pagada', 'entregada') AND v.payment_method='transferencia' THEN v.total ELSE 0 END), 0) AS pagado_transferencia,
			COALESCE(SUM(v.total), 0) AS total
		FROM ventas v
		WHERE v.vendedor_id = $1 AND v.estado != 'cancelada'
	`, vendedorID).Scan(
		&summary.VentasTotales,
		&summary.VentasSinPagar,
		&summary.VentasPagadas,
		&summary.VentasEntregadas,
		&summary.TotalDelivery,
		&summary.TotalRetiro,
		&summary.Deuda,
		&summary.DeudaEfectivo,
		&summary.DeudaTransferencia,
		&summary.Pagado,
		&summary.PagadoEfectivo,
		&summary.PagadoTransferencia,
		&summary.Total,
	)
	if err != nil {
		return nil, err
	}

	if err := loadVendorSummaryProducts(qCtx, ex, vendedorID, summary); err != nil {
		return nil, err
	}
	if err := loadVendorSummaryDesglose(qCtx, ex, vendedorID, summary); err != nil {
		return nil, err
	}
	if err := r.loadVendorSummaryDebtors(qCtx, ex, vendedorID, summary); err != nil {
		return nil, err
	}

	return summary, nil
}

// mapNotFound converts sql.ErrNoRows to domain.ErrNotFound.
func mapNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
