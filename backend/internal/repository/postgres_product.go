package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
)

// PostgresProductRepository implements ProductRepository backed by PostgreSQL.
type PostgresProductRepository struct {
	db      *sql.DB
	timeout time.Duration
}

// NewPostgresProductRepository constructs a PostgresProductRepository.
func NewPostgresProductRepository(db *sql.DB, timeout time.Duration) *PostgresProductRepository {
	return &PostgresProductRepository{db: db, timeout: timeout}
}

func attachComboComponents(ctx context.Context, ex DBTX, productos []domain.Producto) error {
	var comboIDs []int
	prodMap := make(map[int]*domain.Producto, len(productos))
	for i := range productos {
		prodMap[productos[i].ID] = &productos[i]
		if productos[i].EsCombo {
			comboIDs = append(comboIDs, productos[i].ID)
		}
	}
	if len(comboIDs) == 0 {
		return nil
	}

	compRows, err := ex.QueryContext(ctx, `
		SELECT combo_id, producto_id, cantidad
		FROM combo_productos
		WHERE combo_id = ANY($1)
	`, pq.Array(comboIDs))
	if err != nil {
		return err
	}
	defer func() { _ = compRows.Close() }()

	for compRows.Next() {
		var comp domain.ComboProducto
		if err := compRows.Scan(&comp.ComboID, &comp.ProductoID, &comp.Cantidad); err != nil {
			return err
		}
		if p, ok := prodMap[comp.ComboID]; ok {
			p.Componentes = append(p.Componentes, comp)
		}
	}
	return compRows.Err()
}

func (r *PostgresProductRepository) ListActive(ctx context.Context) ([]domain.Producto, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	rows, err := ex.QueryContext(qCtx, `
		SELECT id, tipo_pizza, COALESCE(descripcion, ''), precio, activo, es_combo, created_at
		FROM productos
		WHERE activo = TRUE
		ORDER BY tipo_pizza
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	productos := []domain.Producto{}
	for rows.Next() {
		var p domain.Producto
		if err := rows.Scan(&p.ID, &p.TipoPizza, &p.Descripcion, &p.Precio, &p.Activo, &p.EsCombo, &p.CreatedAt); err != nil {
			return nil, err
		}
		productos = append(productos, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := attachComboComponents(qCtx, ex, productos); err != nil {
		return nil, err
	}
	return productos, nil
}

func (r *PostgresProductRepository) GetActivePrice(ctx context.Context, productID int) (float64, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var price float64
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT precio FROM productos WHERE id = $1 AND activo = TRUE
	`, productID).Scan(&price)
	if err != nil {
		return 0, mapNotFound(err)
	}
	return price, nil
}

func (r *PostgresProductRepository) Create(ctx context.Context, req *domain.CreateProductRequest) (int64, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	var id int64
	err := ex.QueryRowContext(qCtx, `
		INSERT INTO productos (tipo_pizza, descripcion, precio, activo, es_combo)
		VALUES ($1, $2, $3, TRUE, $4)
		RETURNING id
	`, req.TipoPizza, req.Descripcion, req.Precio, req.EsCombo).Scan(&id)
	if err != nil {
		return 0, err
	}

	if req.EsCombo && len(req.Componentes) > 0 {
		for _, comp := range req.Componentes {
			if _, err := ex.ExecContext(qCtx, `
				INSERT INTO combo_productos (combo_id, producto_id, cantidad)
				VALUES ($1, $2, $3)
			`, id, comp.ProductoID, comp.Cantidad); err != nil {
				return 0, err
			}
		}
	}

	return id, nil
}

func (r *PostgresProductRepository) Update(ctx context.Context, id int, req *domain.UpdateProductRequest) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	res, err := ex.ExecContext(qCtx, `
		UPDATE productos
		SET tipo_pizza = $1, precio = $2, descripcion = $3, activo = $4, es_combo = $5
		WHERE id = $6
	`, req.TipoPizza, req.Precio, req.Descripcion, req.Activo, req.EsCombo, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}

	if _, err := ex.ExecContext(qCtx, `DELETE FROM combo_productos WHERE combo_id = $1`, id); err != nil {
		return err
	}

	if req.EsCombo && len(req.Componentes) > 0 {
		for _, comp := range req.Componentes {
			if _, err := ex.ExecContext(qCtx, `
				INSERT INTO combo_productos (combo_id, producto_id, cantidad)
				VALUES ($1, $2, $3)
			`, id, comp.ProductoID, comp.Cantidad); err != nil {
				return err
			}
		}
	}

	return nil
}

func (r *PostgresProductRepository) SoftDelete(ctx context.Context, id int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		UPDATE productos SET activo = FALSE WHERE id = $1
	`, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
