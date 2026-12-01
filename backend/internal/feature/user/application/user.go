package application

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/user/domain"
	"pinshaoshao/internal/transaction"

	"pinshaoshao/internal/security"
)

type LoginInput struct {
	Username string
	Password string
}

type RegisterUserInput struct {
	Username string
	Password string
	Email    string
}

// UserRepository is the persistence the user service depends on.
type UserRepository interface {
	GetUserByUsername(ctx context.Context, username string) (*domain.User, error)
	CreateUser(ctx context.Context, user *domain.User) error
	CreateSession(ctx context.Context, user *domain.User, tokenHash []byte) error
	GetUserBySessionTokenHash(ctx context.Context, tokenHash []byte) (*domain.User, error)
	DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error
	UpdateUserStatus(ctx context.Context, userID int, status domain.UserStatus) (bool, error)
}

type UserService struct {
	userRepository UserRepository
	transactor     transaction.Runner
}

func NewUserService(
	userRepository UserRepository,
	transactor transaction.Runner,
) *UserService {
	return &UserService{
		userRepository: userRepository,
		transactor:     transactor,
	}
}

func (s *UserService) Login(ctx context.Context, input LoginInput) (string, error) {
	user, err := s.userRepository.GetUserByUsername(ctx, input.Username)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			security.DummyVerify(input.Password)
			return "", fmt.Errorf("service.Login: %w", domain.ErrInvalidCredentials)
		}
		return "", fmt.Errorf("service.Login: get user by username: %w", err)
	}

	res, err := security.VerifyPassword(input.Password, user.PasswordHash)
	if err != nil {
		return "", fmt.Errorf("service.Login: verify password: %w: %w", domain.ErrInvalidCredentials, err)
	}
	if !res {
		return "", fmt.Errorf("service.Login: verify password: %w", domain.ErrInvalidCredentials)
	}

	if !user.IsActive() {
		return "", fmt.Errorf("service.Login: %w", domain.ErrUserBanned)
	}

	token, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return "", fmt.Errorf("service.Login: generate session token: %w", err)
	}

	if err := s.userRepository.CreateSession(ctx, user, tokenHash); err != nil {
		return "", fmt.Errorf("service.Login: create session: %w", err)
	}

	return token, nil
}

func (s *UserService) Register(ctx context.Context, input RegisterUserInput) (string, error) {
	passwordHash, err := security.HashPassword(input.Password)
	if err != nil {
		return "", fmt.Errorf("service.Register: hash password: %w", err)
	}

	user := &domain.User{
		Username:     input.Username,
		PasswordHash: passwordHash,
		Email:        input.Email,
	}

	token, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return "", fmt.Errorf("service.Register: generate session token: %w", err)
	}

	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.userRepository.CreateUser(ctx, user); err != nil {
			return err
		}
		return s.userRepository.CreateSession(ctx, user, tokenHash)
	})
	if err != nil {
		return "", fmt.Errorf("service.Register: create user with session: %w", err)
	}

	return token, nil
}

// Authenticate resolves a session token to an active user.
func (s *UserService) Authenticate(ctx context.Context, token string) (*domain.User, error) {
	if token == "" {
		return nil, fmt.Errorf("service.Authenticate: %w", domain.ErrUnauthorized)
	}

	user, err := s.userRepository.GetUserBySessionTokenHash(ctx, security.HashSessionToken(token))
	if err != nil {
		return nil, fmt.Errorf("service.Authenticate: %w", err)
	}

	if !user.IsActive() {
		return nil, fmt.Errorf("service.Authenticate: %w", domain.ErrUserBanned)
	}

	return user, nil
}

// Logout revokes the session identified by token.
func (s *UserService) Logout(ctx context.Context, token string) error {
	if token == "" {
		return fmt.Errorf("service.Logout: %w", domain.ErrUnauthorized)
	}

	err := s.userRepository.DeleteSessionByTokenHash(ctx, security.HashSessionToken(token))
	if err != nil {
		return fmt.Errorf("service.Logout: delete session: %w", err)
	}

	return nil
}

// SetStatusForAdmin updates a user's account status for the admin console.
func (s *UserService) SetStatusForAdmin(ctx context.Context, userID int, status string) (bool, error) {
	userStatus := domain.UserStatus(status)
	if userStatus != domain.UserStatusActive && userStatus != domain.UserStatusBanned {
		return false, fmt.Errorf("service.SetStatusForAdmin: invalid user status %q", status)
	}
	found, err := s.userRepository.UpdateUserStatus(ctx, userID, userStatus)
	if err != nil {
		return false, fmt.Errorf("service.SetStatusForAdmin: %w", err)
	}
	return found, nil
}
