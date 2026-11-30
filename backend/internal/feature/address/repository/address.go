package repository

import (
	"context"
	"errors"
	"fmt"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/address/apperr"
	"pinshaoshao/internal/feature/address/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	addressLockNamespace = 1001
	addressColumns       = `id, user_id, receiver_name, receiver_phone, shipping_address,
is_default, created_at, updated_at`
)

type AddressRepository struct {
	pool *pgxpool.Pool
}

func NewAddressRepository(pool *pgxpool.Pool) *AddressRepository {
	return &AddressRepository{pool: pool}
}

func (r *AddressRepository) ListByUserID(
	ctx context.Context,
	userID int,
) ([]model.Address, error) {
	const query = `SELECT ` + addressColumns + `
FROM user_addresses
WHERE user_id = $1
ORDER BY is_default DESC, updated_at DESC, id DESC`

	rows, err := database.Conn(ctx, r.pool).Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListByUserID: %w", err)
	}
	defer rows.Close()

	addresses := make([]model.Address, 0)
	for rows.Next() {
		address, err := scanAddress(rows)
		if err != nil {
			return nil, fmt.Errorf("repository.ListByUserID: %w", err)
		}
		addresses = append(addresses, *address)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.ListByUserID: %w", err)
	}
	return addresses, nil
}

func (r *AddressRepository) LockUser(ctx context.Context, userID int) error {
	if _, err := database.Conn(ctx, r.pool).Exec(
		ctx,
		`SELECT pg_advisory_xact_lock($1, $2)`,
		addressLockNamespace,
		userID,
	); err != nil {
		return fmt.Errorf("repository.LockUser: %w", err)
	}
	return nil
}

func (r *AddressRepository) HasAddresses(ctx context.Context, userID int) (bool, error) {
	var exists bool
	if err := database.Conn(ctx, r.pool).QueryRow(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM user_addresses WHERE user_id = $1)`,
		userID,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("repository.HasAddresses: %w", err)
	}
	return exists, nil
}

func (r *AddressRepository) Create(
	ctx context.Context,
	userID int,
	address model.Address,
) (*model.Address, error) {
	const query = `INSERT INTO user_addresses (
    user_id, receiver_name, receiver_phone, shipping_address, is_default
) VALUES ($1, $2, $3, $4, $5)
RETURNING ` + addressColumns

	created, err := scanAddress(database.Conn(ctx, r.pool).QueryRow(
		ctx,
		query,
		userID,
		address.ReceiverName,
		address.ReceiverPhone,
		address.ShippingAddress,
		address.IsDefault,
	))
	if err != nil {
		return nil, fmt.Errorf("repository.Create: %w", err)
	}
	return created, nil
}

func (r *AddressRepository) GetByID(
	ctx context.Context,
	userID int,
	addressID int,
	forUpdate bool,
) (*model.Address, error) {
	query := `SELECT ` + addressColumns + `
FROM user_addresses
WHERE id = $1 AND user_id = $2`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	address, err := scanAddress(database.Conn(ctx, r.pool).QueryRow(ctx, query, addressID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repository.GetByID: %w", err)
	}
	return address, nil
}

func (r *AddressRepository) ClearDefault(ctx context.Context, userID int) error {
	const query = `UPDATE user_addresses
SET is_default = false, updated_at = now()
WHERE user_id = $1 AND is_default`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, userID); err != nil {
		return fmt.Errorf("repository.ClearDefault: %w", err)
	}
	return nil
}

func (r *AddressRepository) ClearOtherDefaults(
	ctx context.Context,
	userID int,
	addressID int,
) error {
	const query = `UPDATE user_addresses
SET is_default = false, updated_at = now()
WHERE user_id = $1 AND id <> $2 AND is_default`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, userID, addressID); err != nil {
		return fmt.Errorf("repository.ClearOtherDefaults: %w", err)
	}
	return nil
}

func (r *AddressRepository) Update(
	ctx context.Context,
	userID int,
	addressID int,
	address model.Address,
) (*model.Address, error) {
	const query = `UPDATE user_addresses
SET receiver_name = $3,
    receiver_phone = $4,
    shipping_address = $5,
    is_default = $6,
    updated_at = now()
WHERE id = $1 AND user_id = $2
RETURNING ` + addressColumns

	updated, err := scanAddress(database.Conn(ctx, r.pool).QueryRow(
		ctx,
		query,
		addressID,
		userID,
		address.ReceiverName,
		address.ReceiverPhone,
		address.ShippingAddress,
		address.IsDefault,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("repository.Update: %w", apperr.ErrAddressNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("repository.Update: %w", err)
	}
	return updated, nil
}

func (r *AddressRepository) Delete(ctx context.Context, userID int, addressID int) error {
	tag, err := database.Conn(ctx, r.pool).Exec(
		ctx,
		`DELETE FROM user_addresses WHERE id = $1 AND user_id = $2`,
		addressID,
		userID,
	)
	if err != nil {
		return fmt.Errorf("repository.Delete: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("repository.Delete: %w", apperr.ErrAddressNotFound)
	}
	return nil
}

func (r *AddressRepository) Latest(ctx context.Context, userID int) (*model.Address, error) {
	const query = `SELECT ` + addressColumns + `
FROM user_addresses
WHERE user_id = $1
ORDER BY created_at DESC, id DESC
LIMIT 1`

	address, err := scanAddress(database.Conn(ctx, r.pool).QueryRow(ctx, query, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("repository.Latest: %w", err)
	}
	return address, nil
}

func (r *AddressRepository) SetDefault(
	ctx context.Context,
	userID int,
	addressID int,
) (*model.Address, error) {
	const query = `UPDATE user_addresses
SET is_default = true, updated_at = now()
WHERE id = $1 AND user_id = $2
RETURNING ` + addressColumns

	address, err := scanAddress(database.Conn(ctx, r.pool).QueryRow(ctx, query, addressID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("repository.SetDefault: %w", apperr.ErrAddressNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("repository.SetDefault: %w", err)
	}
	return address, nil
}

func scanAddress(row pgx.Row) (*model.Address, error) {
	var address model.Address

	err := row.Scan(
		&address.ID,
		&address.UserID,
		&address.ReceiverName,
		&address.ReceiverPhone,
		&address.ShippingAddress,
		&address.IsDefault,
		&address.CreatedAt,
		&address.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &address, nil
}
