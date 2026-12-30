package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
)

// PostgresIdempotencyRepository persists and replays idempotent POST responses in PostgreSQL.
type PostgresIdempotencyRepository struct {
	db      *sql.DB
	timeout time.Duration
}

// NewPostgresIdempotencyRepository constructs a PostgresIdempotencyRepository.
func NewPostgresIdempotencyRepository(db *sql.DB, timeout time.Duration) *PostgresIdempotencyRepository {
	return &PostgresIdempotencyRepository{db: db, timeout: timeout}
}

func (r *PostgresIdempotencyRepository) Get(ctx context.Context, key, endpoint string) (int, []byte, bool, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var statusCode int
	var body []byte
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT status_code, response_body
		FROM idempotency_keys
		WHERE key = $1 AND endpoint = $2
	`, key, endpoint).Scan(&statusCode, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, false, nil
	}
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			return 0, nil, false, nil
		}
		return 0, nil, false, err
	}
	return statusCode, body, true, nil
}

func (r *PostgresIdempotencyRepository) Save(ctx context.Context, key, endpoint string, statusCode int, body []byte) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	_, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		INSERT INTO idempotency_keys (key, endpoint, status_code, response_body)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (key) DO NOTHING
	`, key, endpoint, statusCode, string(body))
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			return nil
		}
		return err
	}
	return nil
}
