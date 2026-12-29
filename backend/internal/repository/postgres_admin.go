package repository

import (
	"context"
	"database/sql"
	"time"
)

// PostgresAdminRepository implements AdminRepository backed by PostgreSQL.
type PostgresAdminRepository struct {
	db      *sql.DB
	timeout time.Duration
}

// NewPostgresAdminRepository constructs a PostgresAdminRepository.
func NewPostgresAdminRepository(db *sql.DB, timeout time.Duration) *PostgresAdminRepository {
	return &PostgresAdminRepository{db: db, timeout: timeout}
}

// ClearOperationalData deletes operational records respecting foreign-key order (runs inside caller tx).
func (r *PostgresAdminRepository) ClearOperationalData(ctx context.Context) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	statements := []string{
		"DELETE FROM detalle_ventas",
		"DELETE FROM ventas",
		"DELETE FROM clientes",
		"DELETE FROM vendedores",
		"DELETE FROM productos",
	}
	for _, stmt := range statements {
		if _, err := ex.ExecContext(qCtx, stmt); err != nil {
			return err
		}
	}
	return nil
}
