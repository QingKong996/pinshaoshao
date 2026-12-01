package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txContextKey struct{}

var ErrTransactionRequired = errors.New("database transaction required")

// TxManager executes callbacks inside a database transaction propagated via context.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(context.Context) error) error
}

type Transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

func (t *Transactor) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	if _, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok {
		return fn(ctx)
	}
	return pgx.BeginTxFunc(ctx, t.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, txContextKey{}, tx))
	})
}

// Conn returns the active transaction stored in ctx, or falls back to pool.
func Conn(ctx context.Context, pool *pgxpool.Pool) DBTX {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok {
		return tx
	}
	return pool
}

func RequireTx(ctx context.Context) (DBTX, error) {
	if tx, ok := ctx.Value(txContextKey{}).(pgx.Tx); ok {
		return tx, nil
	}
	return nil, ErrTransactionRequired
}
