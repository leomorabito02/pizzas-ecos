package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type txCtxKey struct{}

// SQLTxManager manages PostgreSQL transactions propagated via context.Context.
type SQLTxManager struct {
	db      *sql.DB
	timeout time.Duration
}

// NewSQLTxManager constructs a SQLTxManager using the provided pool and default query timeout.
func NewSQLTxManager(db *sql.DB, timeout time.Duration) *SQLTxManager {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &SQLTxManager{db: db, timeout: timeout}
}

// WithTx executes fn inside a READ COMMITTED transaction, rolling back on error or panic.
func (m *SQLTxManager) WithTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if _, alreadyInTx := ctx.Value(txCtxKey{}).(*sql.Tx); alreadyInTx {
		return fn(ctx)
	}

	txCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	tx, err := m.db.BeginTx(txCtx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	defer func() {
		if rec := recover(); rec != nil {
			_ = tx.Rollback()
			panic(rec)
		}
	}()

	ctxWithTx := context.WithValue(txCtx, txCtxKey{}, tx)
	if err := fn(ctxWithTx); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}

// execerFromContext returns the active *sql.Tx if present in ctx, otherwise falls back to *sql.DB.
func execerFromContext(ctx context.Context, db *sql.DB) DBTX {
	if tx, ok := ctx.Value(txCtxKey{}).(*sql.Tx); ok && tx != nil {
		return tx
	}
	return db
}

// withQueryTimeout ensures standalone queries do not hang indefinitely if ctx has no deadline.
func withQueryTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {
			// No-op cancel: caller's context already carries a deadline.
		}
	}
	if d <= 0 {
		d = 10 * time.Second
	}
	return context.WithTimeout(ctx, d)
}
