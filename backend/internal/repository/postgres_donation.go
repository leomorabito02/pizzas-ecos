package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/logger"
	"pizzas-ecos/internal/security"
)

// PostgresDonationRepository implements DonationRepository backed by PostgreSQL with AES-256-GCM PII encryption.
type PostgresDonationRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresDonationRepository constructs a PostgresDonationRepository.
func NewPostgresDonationRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresDonationRepository {
	return &PostgresDonationRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresDonationRepository) Create(ctx context.Context, req *domain.CreateDonationRequest) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var nombreVal sql.NullString
	if req.Nombre != "" {
		enc, err := r.crypto.Encrypt(req.Nombre)
		if err != nil {
			return 0, fmt.Errorf("encrypting donor name: %w", err)
		}
		nombreVal = sql.NullString{String: enc, Valid: true}
	}

	var telVal sql.NullString
	if req.Telefono != 0 {
		enc, err := r.crypto.Encrypt(fmt.Sprintf("%d", int(req.Telefono)))
		if err != nil {
			return 0, fmt.Errorf("encrypting donor phone: %w", err)
		}
		telVal = sql.NullString{String: enc, Valid: true}
	}

	var id int64
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		INSERT INTO donaciones (nombre, telefono, monto, payment_method, estado)
		VALUES ($1, $2, $3, $4, 'pagada')
		RETURNING id
	`, nombreVal, telVal, req.Monto, req.PaymentMethod).Scan(&id)
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

func (r *PostgresDonationRepository) scanDonationRow(rows *sql.Rows) (domain.Donacion, error) {
	var d domain.Donacion
	var encNombre, encTel string
	if err := rows.Scan(&d.ID, &encNombre, &encTel, &d.Monto, &d.PaymentMethod, &d.Estado, &d.CreatedAt); err != nil {
		return d, err
	}
	d.Nombre = "Anónimo"
	if encNombre != "" {
		if dec, err := r.crypto.Decrypt(encNombre); err == nil {
			d.Nombre = dec
		} else {
			d.Nombre = encNombre
		}
	}
	if encTel != "" {
		if decTel, err := r.crypto.Decrypt(encTel); err == nil {
			var tel int
			_, _ = fmt.Sscanf(decTel, "%d", &tel)
			if tel > 0 {
				d.Telefono = &tel
			}
		}
	}
	return d, nil
}

func (r *PostgresDonationRepository) List(ctx context.Context, limit, offset int) ([]domain.Donacion, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT id, COALESCE(nombre, ''), COALESCE(telefono, ''), monto, payment_method, estado, created_at
		FROM donaciones
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			logger.Warn("donaciones table does not exist yet; returning empty list", nil)
			return []domain.Donacion{}, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	list := []domain.Donacion{}
	for rows.Next() {
		d, err := r.scanDonationRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *PostgresDonationRepository) GetSummary(ctx context.Context) (domain.DonationSummary, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var summary domain.DonationSummary
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN payment_method='efectivo' THEN monto ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN payment_method='transferencia' THEN monto ELSE 0 END), 0),
			COALESCE(SUM(monto), 0)
		FROM donaciones
		WHERE estado = 'pagada'
	`).Scan(&summary.Count, &summary.Efectivo, &summary.Transferencia, &summary.Total)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			logger.Warn("donaciones table does not exist yet; returning zero summary", nil)
			return summary, nil
		}
		return summary, err
	}
	return summary, nil
}

func (r *PostgresDonationRepository) Delete(ctx context.Context, id int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `DELETE FROM donaciones WHERE id = $1`, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
