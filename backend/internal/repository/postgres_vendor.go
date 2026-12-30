package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

// PostgresVendorRepository implements VendorRepository backed by PostgreSQL with AES-256-GCM encryption.
type PostgresVendorRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresVendorRepository constructs a PostgresVendorRepository.
func NewPostgresVendorRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresVendorRepository {
	return &PostgresVendorRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresVendorRepository) List(ctx context.Context) ([]domain.Vendedor, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `SELECT id, nombre FROM vendedores ORDER BY nombre`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	vendedores := []domain.Vendedor{}
	for rows.Next() {
		var v domain.Vendedor
		var encNombre string
		if err := rows.Scan(&v.ID, &encNombre); err != nil {
			return nil, err
		}
		dec, err := r.crypto.Decrypt(encNombre)
		if err != nil {
			return nil, fmt.Errorf("decrypting vendor %d: %w", v.ID, err)
		}
		v.Nombre = dec
		vendedores = append(vendedores, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return vendedores, nil
}

func (r *PostgresVendorRepository) GetByID(ctx context.Context, id int) (*domain.Vendedor, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var v domain.Vendedor
	var encNombre string
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT id, nombre FROM vendedores WHERE id = $1
	`, id).Scan(&v.ID, &encNombre)
	if err != nil {
		return nil, mapNotFound(err)
	}
	dec, err := r.crypto.Decrypt(encNombre)
	if err != nil {
		return nil, fmt.Errorf("decrypting vendor %d: %w", v.ID, err)
	}
	v.Nombre = dec
	return &v, nil
}

func (r *PostgresVendorRepository) GetIDByName(ctx context.Context, name string) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var id int
	hash := r.crypto.HMACField(name)
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT id FROM vendedores WHERE nombre_hash = $1
	`, hash).Scan(&id)
	if err != nil {
		return 0, mapNotFound(err)
	}
	return id, nil
}

func (r *PostgresVendorRepository) Create(ctx context.Context, name string) (int64, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	enc, err := r.crypto.Encrypt(name)
	if err != nil {
		return 0, fmt.Errorf("encrypting vendor name: %w", err)
	}
	hash := r.crypto.HMACField(name)

	var id int64
	err = execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		INSERT INTO vendedores (nombre, nombre_hash) VALUES ($1, $2) RETURNING id
	`, enc, hash).Scan(&id)
	return id, err
}

func (r *PostgresVendorRepository) Update(ctx context.Context, id int, name string) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	enc, err := r.crypto.Encrypt(name)
	if err != nil {
		return fmt.Errorf("encrypting vendor name: %w", err)
	}
	hash := r.crypto.HMACField(name)

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		UPDATE vendedores SET nombre = $1, nombre_hash = $2 WHERE id = $3
	`, enc, hash, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresVendorRepository) Delete(ctx context.Context, id int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `DELETE FROM vendedores WHERE id = $1`, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
