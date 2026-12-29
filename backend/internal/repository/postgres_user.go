package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"pizzas-ecos/internal/domain"
	"pizzas-ecos/internal/security"
)

// PostgresUserRepository implements UserRepository backed by PostgreSQL.
type PostgresUserRepository struct {
	db      *sql.DB
	crypto  *security.CryptoService
	timeout time.Duration
}

// NewPostgresUserRepository constructs a PostgresUserRepository.
func NewPostgresUserRepository(db *sql.DB, crypto *security.CryptoService, timeout time.Duration) *PostgresUserRepository {
	return &PostgresUserRepository{db: db, crypto: crypto, timeout: timeout}
}

func (r *PostgresUserRepository) List(ctx context.Context) ([]domain.User, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	rows, err := execerFromContext(qCtx, r.db).QueryContext(qCtx, `SELECT id, username, rol FROM usuarios ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []domain.User{}
	for rows.Next() {
		var u domain.User
		var encUsername string
		if err := rows.Scan(&u.ID, &encUsername, &u.Rol); err != nil {
			return nil, err
		}
		dec, err := r.crypto.Decrypt(encUsername)
		if err != nil {
			return nil, fmt.Errorf("decrypting username %d: %w", u.ID, err)
		}
		u.Username = dec
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}

func (r *PostgresUserRepository) GetByUsername(ctx context.Context, username string) (*domain.User, string, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var u domain.User
	var encUsername, passwordHash string
	hash := r.crypto.HMACField(username)
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT id, username, rol, password_hash FROM usuarios WHERE username_hash = $1
	`, hash).Scan(&u.ID, &encUsername, &u.Rol, &passwordHash)
	if err != nil {
		return nil, "", mapNotFound(err)
	}

	dec, err := r.crypto.Decrypt(encUsername)
	if err != nil {
		return nil, "", fmt.Errorf("decrypting username: %w", err)
	}
	u.Username = dec
	return &u, passwordHash, nil
}

func (r *PostgresUserRepository) ExistsByUsername(ctx context.Context, username string) (bool, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	var exists bool
	hash := r.crypto.HMACField(username)
	err := execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		SELECT EXISTS(SELECT 1 FROM usuarios WHERE username_hash = $1)
	`, hash).Scan(&exists)
	return exists, err
}

func (r *PostgresUserRepository) Create(ctx context.Context, username, passwordHash, role string) (int, error) {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	encUsername, err := r.crypto.Encrypt(username)
	if err != nil {
		return 0, fmt.Errorf("encrypting username: %w", err)
	}
	hash := r.crypto.HMACField(username)

	var id int64
	err = execerFromContext(qCtx, r.db).QueryRowContext(qCtx, `
		INSERT INTO usuarios (username, username_hash, password_hash, rol)
		VALUES ($1, $2, $3, $4) RETURNING id
	`, encUsername, hash, passwordHash, role).Scan(&id)
	return int(id), err
}

func (r *PostgresUserRepository) Update(ctx context.Context, id int, username, passwordHash, role string) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	encUsername, err := r.crypto.Encrypt(username)
	if err != nil {
		return fmt.Errorf("encrypting username: %w", err)
	}
	hash := r.crypto.HMACField(username)

	ex := execerFromContext(qCtx, r.db)
	var res sql.Result
	if passwordHash != "" {
		res, err = ex.ExecContext(qCtx, `
			UPDATE usuarios SET username = $1, username_hash = $2, password_hash = $3, rol = $4 WHERE id = $5
		`, encUsername, hash, passwordHash, role, id)
	} else {
		res, err = ex.ExecContext(qCtx, `
			UPDATE usuarios SET username = $1, username_hash = $2, rol = $3 WHERE id = $4
		`, encUsername, hash, role, id)
	}
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresUserRepository) Delete(ctx context.Context, id int) error {
	qCtx, cancel := withQueryTimeout(ctx, r.timeout)
	defer cancel()

	res, err := execerFromContext(qCtx, r.db).ExecContext(qCtx, `DELETE FROM usuarios WHERE id = $1`, id)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
