//go:build integration

package infrastructure_test

import (
	"context"
	userinfra "pinshaoshao/internal/feature/user/infrastructure"
	"testing"

	"pinshaoshao/internal/feature/user/domain"
)

func TestUserRepositoryCreateUser(t *testing.T) {
	ctx := context.Background()
	userRepository := userinfra.NewUserRepository(testPool)

	t.Run("creates an active user", func(t *testing.T) {
		resetDatabase(t)

		user := &domain.User{
			Username:     testUserUsername,
			PasswordHash: testUserPassword,
			Email:        testUserEmail,
		}
		if err := userRepository.CreateUser(ctx, user); err != nil {
			t.Fatalf("create user: %v", err)
		}
		if user.ID == 0 {
			t.Fatal("user ID was not assigned")
		}

		got, err := userRepository.GetUserByUsername(ctx, testUserUsername)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		if got.ID != user.ID || got.Username != user.Username {
			t.Fatalf("user = %+v, want %+v", got, user)
		}
		if got.PasswordHash != testUserPassword {
			t.Fatalf("password hash = %q, want %q", got.PasswordHash, testUserPassword)
		}
		if got.Email != testUserEmail {
			t.Fatalf("email = %q, want %q", got.Email, testUserEmail)
		}
		if got.Status != domain.UserStatusActive {
			t.Fatalf("status = %q, want %q", got.Status, domain.UserStatusActive)
		}
		if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
			t.Fatalf("timestamps are not set: %+v", got)
		}
	})

	t.Run("stores a missing email as an empty string", func(t *testing.T) {
		resetDatabase(t)

		user := &domain.User{
			Username:     testUserUsername,
			PasswordHash: testUserPassword,
		}
		if err := userRepository.CreateUser(ctx, user); err != nil {
			t.Fatalf("create user: %v", err)
		}

		got, err := userRepository.GetUserByUsername(ctx, testUserUsername)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		if got.Email != "" {
			t.Fatalf("email = %q, want empty", got.Email)
		}
	})

	t.Run("rejects a duplicate username", func(t *testing.T) {
		resetDatabase(t)
		insertUser(t)

		err := userRepository.CreateUser(ctx, &domain.User{
			Username:     testUserUsername,
			PasswordHash: testUserPassword,
			Email:        "another@example.com",
		})
		requireErrorIs(t, err, domain.ErrUsernameTaken)
	})

	t.Run("rejects a duplicate email", func(t *testing.T) {
		resetDatabase(t)
		insertUser(t)

		err := userRepository.CreateUser(ctx, &domain.User{
			Username:     "alice02",
			PasswordHash: testUserPassword,
			Email:        testUserEmail,
		})
		requireErrorIs(t, err, domain.ErrEmailTaken)
	})

	t.Run("returns not found for an unknown username", func(t *testing.T) {
		resetDatabase(t)

		_, err := userRepository.GetUserByUsername(ctx, testUserUsername)
		requireErrorIs(t, err, domain.ErrUserNotFound)
	})
}

func TestUserRepositorySessions(t *testing.T) {
	ctx := context.Background()
	userRepository := userinfra.NewUserRepository(testPool)

	t.Run("creates and resolves a session", func(t *testing.T) {
		resetDatabase(t)
		user := insertUser(t)
		tokenHash := []byte("user-session-token")

		if err := userRepository.CreateSession(ctx, user, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}

		got, err := userRepository.GetUserBySessionTokenHash(ctx, tokenHash)
		if err != nil {
			t.Fatalf("get user by session: %v", err)
		}
		if got.ID != user.ID {
			t.Fatalf("user ID = %d, want %d", got.ID, user.ID)
		}
	})

	t.Run("rejects an unknown session", func(t *testing.T) {
		resetDatabase(t)

		_, err := userRepository.GetUserBySessionTokenHash(ctx, []byte("unknown-token"))
		requireErrorIs(t, err, domain.ErrInvalidSession)
	})

	t.Run("rejects an expired session", func(t *testing.T) {
		resetDatabase(t)
		user := insertUser(t)
		tokenHash := []byte("expired-session-token")

		if err := userRepository.CreateSession(ctx, user, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := testPool.Exec(ctx, `UPDATE sessions SET expires_at = now() - INTERVAL '1 hour'`); err != nil {
			t.Fatalf("expire session: %v", err)
		}

		_, err := userRepository.GetUserBySessionTokenHash(ctx, tokenHash)
		requireErrorIs(t, err, domain.ErrInvalidSession)
	})

	t.Run("deletes a session", func(t *testing.T) {
		resetDatabase(t)
		user := insertUser(t)
		tokenHash := []byte("deleted-session-token")

		if err := userRepository.CreateSession(ctx, user, tokenHash); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if err := userRepository.DeleteSessionByTokenHash(ctx, tokenHash); err != nil {
			t.Fatalf("delete session: %v", err)
		}

		_, err := userRepository.GetUserBySessionTokenHash(ctx, tokenHash)
		requireErrorIs(t, err, domain.ErrInvalidSession)
	})
}
