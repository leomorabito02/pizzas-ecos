package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

const pgUndefinedColumnCode = "42703"

func isUndefinedColumn(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == pgUndefinedColumnCode
}

// PostgresCustomerRepository implements CustomerRepository backed by PostgreSQL,
// isolating customers by (vendedor_id, nombre_hash, telefono_hash).
type PostgresCustomerRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresCustomerRepository constructs a PostgresCustomerRepository.
func NewPostgresCustomerRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresCustomerRepository {
	return &PostgresCustomerRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresCustomerRepository) phoneHash(phone int) string {
	if phone <= 0 {
		return ""
	}
	return r.crypto.HMACField(strconv.Itoa(phone))
}

func (r *PostgresCustomerRepository) GetByVendor(ctx context.Context) (map[string][]domain.Cliente, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	result := make(map[string][]domain.Cliente)
	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT
			v.nombre,
			c.id,
			c.nombre,
			COALESCE(c.telefono, '')
		FROM clientes c
		JOIN vendedores v ON c.vendedor_id = v.id
		ORDER BY c.id ASC
	`)
	if isUndefinedColumn(err) {
		rows, err = execerFromContext(qCtx, r.db).QueryContext(qCtx, `
			SELECT DISTINCT
				v.nombre,
				c.id,
				c.nombre,
				COALESCE(c.telefono, '')
			FROM ventas vt
			JOIN vendedores v ON vt.vendedor_id = v.id
			JOIN clientes c ON vt.cliente_id = c.id
			ORDER BY c.id ASC
		`)
	}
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

		var vendedor string
		if decVendedor, err := r.crypto.Decrypt(encVendedor); err == nil {
			vendedor = decVendedor
		} else {
			vendedor = encVendedor
		}
		if decNombre, err := r.crypto.Decrypt(encNombre); err == nil {
			cliente.Nombre = strings.TrimSpace(decNombre)
		} else {
			cliente.Nombre = strings.TrimSpace(encNombre)
		}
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

	for vName, list := range result {
		sort.Slice(list, func(i, j int) bool {
			li, lj := strings.ToLower(list[i].Nombre), strings.ToLower(list[j].Nombre)
			if li != lj {
				return li < lj
			}
			return list[i].Telefono < list[j].Telefono
		})
		result[vName] = list
	}
	return result, nil
}

func (r *PostgresCustomerRepository) GetByVendorID(ctx context.Context, vendedorID int) ([]domain.Cliente, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `
		SELECT c.id, c.nombre, COALESCE(c.telefono, '')
		FROM clientes c
		WHERE c.vendedor_id = $1
		ORDER BY c.id ASC
	`, vendedorID)
	if isUndefinedColumn(err) {
		rows, err = execerFromContext(qCtx, r.db).QueryContext(qCtx, `
			SELECT DISTINCT c.id, c.nombre, COALESCE(c.telefono, '')
			FROM ventas vt
			JOIN clientes c ON vt.cliente_id = c.id
			WHERE vt.vendedor_id = $1
			ORDER BY c.id ASC
		`, vendedorID)
	}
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
		if decNombre, err := r.crypto.Decrypt(encNombre); err == nil {
			cliente.Nombre = strings.TrimSpace(decNombre)
		} else {
			cliente.Nombre = strings.TrimSpace(encNombre)
		}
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

	sort.Slice(clientes, func(i, j int) bool {
		li, lj := strings.ToLower(clientes[i].Nombre), strings.ToLower(clientes[j].Nombre)
		if li != lj {
			return li < lj
		}
		return clientes[i].Telefono < clientes[j].Telefono
	})
	return clientes, nil
}

// GetByVendorNameAndPhone looks up an exact customer match for (vendedor_id, nombre_hash, telefono_hash),
// lazily backfilling telefono_hash for pre-migration rows so lookups stay idempotent.
func (r *PostgresCustomerRepository) GetByVendorNameAndPhone(ctx context.Context, vendedorID int, name string, phone int) (int, bool, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	ex := execerFromContext(qCtx, r.db)
	nameHash := r.crypto.HMACField(name)
	targetPhoneHash := r.phoneHash(phone)

	rows, err := ex.QueryContext(qCtx, `
		SELECT id, COALESCE(telefono, ''), COALESCE(telefono_hash, '')
		FROM clientes
		WHERE vendedor_id = $1 AND nombre_hash = $2
		ORDER BY id ASC
	`, vendedorID, nameHash)
	if isUndefinedColumn(err) {
		var legacyID int
		err = ex.QueryRowContext(qCtx, `SELECT id FROM clientes WHERE nombre_hash = $1`, nameHash).Scan(&legacyID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, err
		}
		return legacyID, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	defer rows.Close()

	type candidate struct {
		id        int
		encTel    string
		phoneHash string
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.encTel, &c.phoneHash); err != nil {
			return 0, false, err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}

	for _, c := range candidates {
		if c.phoneHash == targetPhoneHash {
			// Legacy row check: if targetPhoneHash is empty and row actually has an encrypted phone, skip it
			if targetPhoneHash == "" && c.encTel != "" {
				continue
			}
			return c.id, true, nil
		}
		// Lazy backfill for pre-migration rows that have encrypted telefono but empty telefono_hash
		if c.phoneHash == "" && c.encTel != "" && targetPhoneHash != "" {
			if decTel, err := r.crypto.Decrypt(c.encTel); err == nil {
				var existingPhone int
				_, _ = fmt.Sscanf(decTel, "%d", &existingPhone)
				if existingPhone == phone {
					_, _ = ex.ExecContext(qCtx, `UPDATE clientes SET telefono_hash = $1 WHERE id = $2`, targetPhoneHash, c.id)
					return c.id, true, nil
				}
			}
		}
	}

	return 0, false, nil
}

// Create inserts a vendor-scoped customer idempotently using the composite unique index.
func (r *PostgresCustomerRepository) Create(ctx context.Context, vendedorID int, name string, phone *int) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	encNombre, err := r.crypto.Encrypt(name)
	if err != nil {
		return 0, fmt.Errorf("encrypting customer name: %w", err)
	}
	nameHash := r.crypto.HMACField(name)

	var encTel sql.NullString
	pHash := ""
	if phone != nil && *phone > 0 {
		enc, err := r.crypto.Encrypt(strconv.Itoa(*phone))
		if err != nil {
			return 0, fmt.Errorf("encrypting customer phone: %w", err)
		}
		encTel = sql.NullString{String: enc, Valid: true}
		pHash = r.phoneHash(*phone)
	}

	var id int64
	err = execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		INSERT INTO clientes (vendedor_id, nombre, nombre_hash, telefono, telefono_hash)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (vendedor_id, nombre_hash, telefono_hash) WHERE vendedor_id IS NOT NULL
		DO UPDATE SET nombre = EXCLUDED.nombre
		RETURNING id
	`, vendedorID, encNombre, nameHash, encTel, pHash).Scan(&id)
	if isUndefinedColumn(err) {
		if encTel.Valid {
			err = execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
				INSERT INTO clientes (nombre, nombre_hash, telefono) VALUES ($1, $2, $3) RETURNING id
			`, encNombre, nameHash, encTel.String).Scan(&id)
		} else {
			err = execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
				INSERT INTO clientes (nombre, nombre_hash) VALUES ($1, $2) RETURNING id
			`, encNombre, nameHash).Scan(&id)
		}
	}
	return int(id), err
}
