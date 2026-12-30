package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
)

const (
	configKeyFechaEntrega = "fecha_entrega"
	configKeyLugarRetiro  = "lugar_retiro"
	pgUndefinedTableCode  = "42P01"
)

// PostgresConfigRepository implements ConfigRepository backed by PostgreSQL.
type PostgresConfigRepository struct {
	db      *sql.DB
	timeout time.Duration
}

// NewPostgresConfigRepository constructs a PostgresConfigRepository.
func NewPostgresConfigRepository(db *sql.DB, timeout time.Duration) *PostgresConfigRepository {
	return &PostgresConfigRepository{db: db, timeout: timeout}
}

// GetEventConfig returns the global delivery date and pickup location.
// Returns an empty EventConfig gracefully if the configuracion table has not been created yet.
func (r *PostgresConfigRepository) GetEventConfig(ctx context.Context) (domain.EventConfig, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var cfg domain.EventConfig
	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT clave, valor
		FROM configuracion
		WHERE clave IN ($1, $2)
	`, configKeyFechaEntrega, configKeyLugarRetiro)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			logger.Warn("configuracion table does not exist yet; returning empty event config", nil)
			return cfg, nil
		}
		return cfg, err
	}
	defer rows.Close()

	for rows.Next() {
		var key, val string
		if err := rows.Scan(&key, &val); err != nil {
			return cfg, err
		}
		switch key {
		case configKeyFechaEntrega:
			cfg.FechaEntrega = val
		case configKeyLugarRetiro:
			cfg.LugarRetiro = val
		}
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

// SaveEventConfig upserts delivery date and pickup location inside the caller transaction.
func (r *PostgresConfigRepository) SaveEventConfig(ctx context.Context, cfg domain.EventConfig) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	entries := [][2]string{
		{configKeyFechaEntrega, cfg.FechaEntrega},
		{configKeyLugarRetiro, cfg.LugarRetiro},
	}

	for _, entry := range entries {
		if _, err := ex.ExecContext(qCtx, `
			INSERT INTO configuracion (clave, valor, updated_at)
			VALUES ($1, $2, CURRENT_TIMESTAMP)
			ON CONFLICT (clave)
			DO UPDATE SET valor = EXCLUDED.valor, updated_at = CURRENT_TIMESTAMP
		`, entry[0], entry[1]); err != nil {
			return err
		}
	}
	return nil
}
