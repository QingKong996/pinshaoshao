package domain

import "errors"

var (
	ErrAdminNotFound        = errors.New("admin not found")
	ErrAdminUsernameTaken   = errors.New("administrator username is already taken")
	ErrInvalidAdminUsername = errors.New("administrator username must be between 5 and 20 characters")
	ErrInvalidAdminPassword = errors.New("administrator password must be between 8 and 128 characters")
	ErrInvalidCredentials   = errors.New("invalid credentials")
	ErrUnauthorized         = errors.New("authentication required")
	ErrInvalidSession       = errors.New("invalid or expired admin session")
	ErrInternalServer       = errors.New("internal server error")
	ErrUserNotFound         = errors.New("user not found")
	ErrShopNotFound         = errors.New("shop not found")
	ErrInvalidStatus        = errors.New("invalid status")
	ErrInvalidListQuery     = errors.New("invalid list query")
)
