package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the query surface shared by *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// QueryStructs maps query columns to struct fields by name.
func QueryStructs[T any](ctx context.Context, db DBTX, query string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

func QueryStruct[T any](ctx context.Context, db DBTX, query string, args ...any) (*T, error) {
	return queryStruct(ctx, db, pgx.RowToAddrOfStructByName[T], query, args...)
}

// QueryPartialStruct leaves fields that are absent from the result at their zero value.
func QueryPartialStruct[T any](ctx context.Context, db DBTX, query string, args ...any) (*T, error) {
	return queryStruct(ctx, db, pgx.RowToAddrOfStructByNameLax[T], query, args...)
}

func queryStruct[T any](ctx context.Context, db DBTX, scan pgx.RowToFunc[*T], query string, args ...any) (*T, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectOneRow(rows, scan)
}
