package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
)

const (
	configKeyFechaEntrega    = "fecha_entrega"
	configKeyLugarRetiro     = "lugar_retiro"
	configKeyVentasHab       = "ventas_habilitadas"
	configKeyEdicionHab      = "edicion_ventas_habilitada"
	configKeyDonacionesHab   = "donaciones_habilitadas"
	configKeyMensajeCierre   = "mensaje_cierre"
	pgUndefinedTableCode     = "42P01"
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

func defaultEventConfig() domain.EventConfig {
	return domain.EventConfig{
		VentasHabilitadas:       true,
		EdicionVentasHabilitada: true,
		DonacionesHabilitadas:   true,
	}
}

func parseConfigBool(val string, fallback bool) bool {
	trimmed := strings.ToLower(strings.TrimSpace(val))
	if trimmed == "" {
		return fallback
	}
	b, err := strconv.ParseBool(trimmed)
	if err != nil {
		return fallback
	}
	return b
}

// GetEventConfig returns shared event settings and operational feature toggles.
// Defaults all operational toggles to true when keys or the configuracion table do not exist yet.
func (r *PostgresConfigRepository) GetEventConfig(ctx context.Context) (domain.EventConfig, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	cfg := defaultEventConfig()
	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT clave, valor
		FROM configuracion
		WHERE clave IN ($1, $2, $3, $4, $5, $6)
	`,
		configKeyFechaEntrega,
		configKeyLugarRetiro,
		configKeyVentasHab,
		configKeyEdicionHab,
		configKeyDonacionesHab,
		configKeyMensajeCierre,
	)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			logger.Warn("configuracion table does not exist yet; returning default event config", nil)
			return cfg, nil
		}
		return cfg, err
	}
	defer func() { _ = rows.Close() }()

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
		case configKeyVentasHab:
			cfg.VentasHabilitadas = parseConfigBool(val, true)
		case configKeyEdicionHab:
			cfg.EdicionVentasHabilitada = parseConfigBool(val, true)
		case configKeyDonacionesHab:
			cfg.DonacionesHabilitadas = parseConfigBool(val, true)
		case configKeyMensajeCierre:
			cfg.MensajeCierre = val
		}
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

// SaveEventConfig upserts event settings and operational toggles inside the caller transaction.
func (r *PostgresConfigRepository) SaveEventConfig(ctx context.Context, cfg domain.EventConfig) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	entries := [][2]string{
		{configKeyFechaEntrega, cfg.FechaEntrega},
		{configKeyLugarRetiro, cfg.LugarRetiro},
		{configKeyVentasHab, strconv.FormatBool(cfg.VentasHabilitadas)},
		{configKeyEdicionHab, strconv.FormatBool(cfg.EdicionVentasHabilitada)},
		{configKeyDonacionesHab, strconv.FormatBool(cfg.DonacionesHabilitadas)},
		{configKeyMensajeCierre, cfg.MensajeCierre},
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
