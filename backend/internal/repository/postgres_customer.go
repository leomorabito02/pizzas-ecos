package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

// PostgresCustomerRepository implements CustomerRepository backed by PostgreSQL.
type PostgresCustomerRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresCustomerRepository constructs a PostgresCustomerRepository.
func NewPostgresCustomerRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresCustomerRepository {
	return &PostgresCustomerRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresCustomerRepository) GetByVendor(ctx context.Context) (map[string][]domain.Cliente, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	result := make(map[string][]domain.Cliente)
	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT DISTINCT
			v.nombre,
			c.id,
			c.nombre,
			COALESCE(c.telefono, '')
		FROM ventas vt
		JOIN vendedores v ON vt.vendedor_id = v.id
		JOIN clientes c ON vt.cliente_id = c.id
		ORDER BY v.nombre, c.nombre
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var encVendedor, encNombre, encTel string
		var cliente domain.Cliente
		if err := rows.Scan(&encVendedor, &cliente.ID, &encNombre, &encTel); err != nil {
			return nil, err
		}

		vendedor, err := r.crypto.Decrypt(encVendedor)
		if err != nil {
			return nil, fmt.Errorf("decrypting vendor in customers: %w", err)
		}
		nombre, err := r.crypto.Decrypt(encNombre)
		if err != nil {
			return nil, fmt.Errorf("decrypting customer %d: %w", cliente.ID, err)
		}
		cliente.Nombre = strings.TrimSpace(nombre)
		if encTel != "" {
			if decTel, err := r.crypto.Decrypt(encTel); err == nil {
				var tel int
				_, _ = fmt.Sscanf(decTel, "%d", &tel)
				cliente.Telefono = tel
			}
		}
		result[vendedor] = append(result[vendedor], cliente)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *PostgresCustomerRepository) GetByVendorID(ctx context.Context, vendedorID int) ([]domain.Cliente, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT DISTINCT c.id, c.nombre, COALESCE(c.telefono, '')
		FROM ventas vt
		JOIN clientes c ON vt.cliente_id = c.id
		WHERE vt.vendedor_id = $1
		ORDER BY c.nombre
	`, vendedorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	clientes := []domain.Cliente{}
	for rows.Next() {
		var cliente domain.Cliente
		var encNombre, encTel string
		if err := rows.Scan(&cliente.ID, &encNombre, &encTel); err != nil {
			return nil, err
		}
		nombre, err := r.crypto.Decrypt(encNombre)
		if err != nil {
			return nil, fmt.Errorf("decrypting customer %d: %w", cliente.ID, err)
		}
		cliente.Nombre = strings.TrimSpace(nombre)
		if encTel != "" {
			if decTel, err := r.crypto.Decrypt(encTel); err == nil {
				var tel int
				_, _ = fmt.Sscanf(decTel, "%d", &tel)
				cliente.Telefono = tel
			}
		}
		clientes = append(clientes, cliente)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return clientes, nil
}

func (r *PostgresCustomerRepository) GetByName(ctx context.Context, name string) (int, int, bool, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var id int
	var encTel sql.NullString
	hash := r.crypto.HMACField(name)
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT id, telefono FROM clientes WHERE nombre_hash = $1
	`, hash).Scan(&id, &encTel)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, err
	}

	tel := 0
	if encTel.Valid && encTel.String != "" {
		if decTel, err := r.crypto.Decrypt(encTel.String); err == nil {
			_, _ = fmt.Sscanf(decTel, "%d", &tel)
		}
	}
	return id, tel, true, nil
}

func (r *PostgresCustomerRepository) Create(ctx context.Context, name string, phone *int) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	encNombre, err := r.crypto.Encrypt(name)
	if err != nil {
		return 0, fmt.Errorf("encrypting customer name: %w", err)
	}
	hash := r.crypto.HMACField(name)

	ex := execerFromContext(qCtx, r.db)
	var id int64
	if phone != nil {
		encTel, err := r.crypto.Encrypt(fmt.Sprintf("%d", *phone))
		if err != nil {
			return 0, fmt.Errorf("encrypting customer phone: %w", err)
		}
		err = ex.QueryRowContext(qCtx, `
			INSERT INTO clientes (nombre, nombre_hash, telefono)
			VALUES ($1, $2, $3) RETURNING id
		`, encNombre, hash, encTel).Scan(&id)
		return int(id), err
	}

	err = ex.QueryRowContext(qCtx, `
		INSERT INTO clientes (nombre, nombre_hash) VALUES ($1, $2) RETURNING id
	`, encNombre, hash).Scan(&id)
	return int(id), err
}

func (r *PostgresCustomerRepository) UpdatePhone(ctx context.Context, id int, phone *int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	if phone == nil {
		_, err := ex.ExecContext(qCtx, `UPDATE clientes SET telefono = NULL WHERE id = $1`, id)
		return err
	}
	encTel, err := r.crypto.Encrypt(fmt.Sprintf("%d", *phone))
	if err != nil {
		return fmt.Errorf("encrypting customer phone: %w", err)
	}
	_, err = ex.ExecContext(qCtx, `UPDATE clientes SET telefono = $1 WHERE id = $2`, encTel, id)
	return err
}
