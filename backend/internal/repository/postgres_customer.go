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

func (r *PostgresCustomerRepository) decryptCustomerFields(encNombre, encTel string) (string, int) {
	nombre := strings.TrimSpace(encNombre)
	if decNombre, err := r.crypto.Decrypt(encNombre); err == nil {
		nombre = strings.TrimSpace(decNombre)
	}
	var tel int
	if encTel != "" {
		if decTel, err := r.crypto.Decrypt(encTel); err == nil {
			_, _ = fmt.Sscanf(decTel, "%d", &tel)
		}
	}
	return nombre, tel
}

func sortClientes(list []domain.Cliente) {
	sort.Slice(list, func(i, j int) bool {
		li, lj := strings.ToLower(list[i].Nombre), strings.ToLower(list[j].Nombre)
		if li != lj {
			return li < lj
		}
		return list[i].Telefono < list[j].Telefono
	})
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
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var encVendedor, encNombre, encTel string
		var cliente domain.Cliente
		if err := rows.Scan(&encVendedor, &cliente.ID, &encNombre, &encTel); err != nil {
			return nil, err
		}

		vendedor := encVendedor
		if decVendedor, err := r.crypto.Decrypt(encVendedor); err == nil {
			vendedor = decVendedor
		}
		cliente.Nombre, cliente.Telefono = r.decryptCustomerFields(encNombre, encTel)
		result[vendedor] = append(result[vendedor], cliente)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for vName, list := range result {
		sortClientes(list)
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
	defer func() { _ = rows.Close() }()

	clientes := []domain.Cliente{}
	for rows.Next() {
		var cliente domain.Cliente
		var encNombre, encTel string
		if err := rows.Scan(&cliente.ID, &encNombre, &encTel); err != nil {
			return nil, err
		}
		cliente.Nombre, cliente.Telefono = r.decryptCustomerFields(encNombre, encTel)
		clientes = append(clientes, cliente)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sortClientes(clientes)
	return clientes, nil
}

type customerCandidate struct {
	id        int
	encTel    string
	phoneHash string
}

func lookupCustomerLegacy(ctx context.Context, ex DBTX, nameHash string) (int, bool, error) {
	var legacyID int
	err := ex.QueryRowContext(ctx, `SELECT id FROM clientes WHERE nombre_hash = $1`, nameHash).Scan(&legacyID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return legacyID, true, nil
}

func (r *PostgresCustomerRepository) matchCustomerCandidate(
	ctx context.Context, ex DBTX, c customerCandidate, phone int, targetPhoneHash string,
) bool {
	if c.phoneHash == targetPhoneHash {
		// Legacy row check: if targetPhoneHash is empty and row actually has an encrypted phone, skip it
		return targetPhoneHash != "" || c.encTel == ""
	}
	// Lazy backfill for pre-migration rows that have encrypted telefono but empty telefono_hash
	if c.phoneHash != "" || c.encTel == "" || targetPhoneHash == "" {
		return false
	}
	decTel, err := r.crypto.Decrypt(c.encTel)
	if err != nil {
		return false
	}
	var existingPhone int
	_, _ = fmt.Sscanf(decTel, "%d", &existingPhone)
	if existingPhone != phone {
		return false
	}
	_, _ = ex.ExecContext(ctx, `UPDATE clientes SET telefono_hash = $1 WHERE id = $2`, targetPhoneHash, c.id)
	return true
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
		return lookupCustomerLegacy(qCtx, ex, nameHash)
	}
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = rows.Close() }()

	var candidates []customerCandidate
	for rows.Next() {
		var c customerCandidate
		if err := rows.Scan(&c.id, &c.encTel, &c.phoneHash); err != nil {
			return 0, false, err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}

	for _, c := range candidates {
		if r.matchCustomerCandidate(qCtx, ex, c, phone, targetPhoneHash) {
			return c.id, true, nil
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
