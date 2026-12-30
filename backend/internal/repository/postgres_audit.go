package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
)

// PostgresAuditRepository implements AuditRepository backed by PostgreSQL.
type PostgresAuditRepository struct {
	db      *sql.DB
	timeout time.Duration
}

// NewPostgresAuditRepository constructs a PostgresAuditRepository.
func NewPostgresAuditRepository(db *sql.DB, timeout time.Duration) *PostgresAuditRepository {
	return &PostgresAuditRepository{db: db, timeout: timeout}
}

func (r *PostgresAuditRepository) Record(ctx context.Context, entry *domain.AuditLog) error {
	if entry == nil {
		return nil
	}

	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var detailsArg interface{}
	if len(entry.Detalles) > 0 {
		b, err := json.Marshal(entry.Detalles)
		if err != nil {
			return fmt.Errorf("marshaling audit details: %w", err)
		}
		detailsArg = string(b)
	}

	var entityID sql.NullString
	if strings.TrimSpace(entry.EntidadID) != "" {
		entityID = sql.NullString{String: strings.TrimSpace(entry.EntidadID), Valid: true}
	}

	resultado := entry.Resultado
	if resultado == "" {
		resultado = "ok"
	}

	_, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `
		INSERT INTO audit_logs (usuario_id, username, rol, accion, entidad, entidad_id, detalles, ip, user_agent, resultado)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`,
		entry.UsuarioID,
		entry.Username,
		entry.Rol,
		entry.Accion,
		entry.Entidad,
		entityID,
		detailsArg,
		entry.IP,
		entry.UserAgent,
		resultado,
	)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			return nil
		}
		return err
	}
	return nil
}

func buildAuditListQuery(filter domain.AuditLogFilter) (string, []interface{}) {
	var where []string
	var args []interface{}
	argIdx := 1

	if filter.UsuarioID > 0 {
		where = append(where, fmt.Sprintf("usuario_id = $%d", argIdx))
		args = append(args, filter.UsuarioID)
		argIdx++
	}
	if filter.Accion != "" {
		where = append(where, fmt.Sprintf("accion = $%d", argIdx))
		args = append(args, filter.Accion)
		argIdx++
	}
	if filter.Entidad != "" {
		where = append(where, fmt.Sprintf("entidad = $%d", argIdx))
		args = append(args, filter.Entidad)
		argIdx++
	}

	query := `
		SELECT id, usuario_id, username, rol, accion, entidad, COALESCE(entidad_id, ''), detalles,
		       COALESCE(ip, ''), COALESCE(user_agent, ''), resultado, created_at
		FROM audit_logs
	`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
	args = append(args, filter.Limit, filter.Offset)
	return query, args
}

func scanAuditLogRow(rows *sql.Rows) (domain.AuditLog, error) {
	var l domain.AuditLog
	var userID sql.NullInt64
	var detailsBytes []byte
	if err := rows.Scan(
		&l.ID,
		&userID,
		&l.Username,
		&l.Rol,
		&l.Accion,
		&l.Entidad,
		&l.EntidadID,
		&detailsBytes,
		&l.IP,
		&l.UserAgent,
		&l.Resultado,
		&l.CreatedAt,
	); err != nil {
		return l, err
	}
	if userID.Valid {
		uid := int(userID.Int64)
		l.UsuarioID = &uid
	}
	if len(detailsBytes) > 0 {
		var parsed map[string]interface{}
		if err := json.Unmarshal(detailsBytes, &parsed); err == nil {
			l.Detalles = parsed
		}
	}
	return l, nil
}

func (r *PostgresAuditRepository) List(ctx context.Context, filter domain.AuditLogFilter) ([]domain.AuditLog, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	query, args := buildAuditListQuery(filter)
	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, query, args...)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedTableCode {
			return []domain.AuditLog{}, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	logs := []domain.AuditLog{}
	for rows.Next() {
		l, err := scanAuditLogRow(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}
