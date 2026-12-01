package repository

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"pinshaoshao/internal/feature/admin/apperr"
	"pinshaoshao/internal/feature/admin/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adminColumns = `id, username, password_hash, created_at, updated_at`

const aliasedAdminColumns = `a.id, a.username, a.password_hash, a.created_at, a.updated_at`

type AdminRepository struct {
	pool *pgxpool.Pool
}

func NewAdminRepository(pool *pgxpool.Pool) *AdminRepository {
	return &AdminRepository{pool: pool}
}

func (r *AdminRepository) GetAdminByUsername(ctx context.Context, username string) (*model.Admin, error) {
	const query = `SELECT ` + adminColumns + ` FROM admins WHERE username = $1`

	admin, err := scanAdmin(r.pool.QueryRow(ctx, query, username))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetAdminByUsername: %w", apperr.ErrAdminNotFound)
		}
		return nil, fmt.Errorf("repository.GetAdminByUsername: %w", err)
	}
	return admin, nil
}

func (r *AdminRepository) GetAdminBySessionTokenHash(ctx context.Context, tokenHash []byte) (*model.Admin, error) {
	const query = `SELECT ` + aliasedAdminColumns + `
FROM admin_sessions s
JOIN admins a ON a.id = s.admin_id
WHERE s.token_hash = $1 AND s.expires_at > now()`

	admin, err := scanAdmin(r.pool.QueryRow(ctx, query, hex.EncodeToString(tokenHash)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository.GetAdminBySessionTokenHash: %w", apperr.ErrInvalidSession)
		}
		return nil, fmt.Errorf("repository.GetAdminBySessionTokenHash: %w", err)
	}
	return admin, nil
}

func (r *AdminRepository) CreateAdmin(ctx context.Context, admin *model.Admin) (bool, error) {
	const query = `INSERT INTO admins (username, password_hash)
VALUES ($1, $2)
ON CONFLICT (username) DO NOTHING
RETURNING id`

	err := r.pool.QueryRow(ctx, query, admin.Username, admin.PasswordHash).Scan(&admin.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("repository.CreateAdmin: %w", err)
	}
	return true, nil
}

func (r *AdminRepository) CreateSession(ctx context.Context, admin *model.Admin, tokenHash []byte) error {
	const query = `INSERT INTO admin_sessions (token_hash, admin_id) VALUES ($1, $2)`

	if _, err := r.pool.Exec(ctx, query, hex.EncodeToString(tokenHash), admin.ID); err != nil {
		return fmt.Errorf("repository.CreateSession: %w", err)
	}
	return nil
}

func (r *AdminRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error {
	const query = `DELETE FROM admin_sessions WHERE token_hash = $1`

	if _, err := r.pool.Exec(ctx, query, hex.EncodeToString(tokenHash)); err != nil {
		return fmt.Errorf("repository.DeleteSessionByTokenHash: %w", err)
	}
	return nil
}

func scanAdmin(row pgx.Row) (*model.Admin, error) {
	var admin model.Admin
	if err := row.Scan(
		&admin.ID,
		&admin.Username,
		&admin.PasswordHash,
		&admin.CreatedAt,
		&admin.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &admin, nil
}
