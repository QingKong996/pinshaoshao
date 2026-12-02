package domain

import "errors"

var (
	ErrShopNotFound             = errors.New(`shop not found`)
	ErrShopBanned               = errors.New(`shop is banned`)
	ErrInvalidShopSession       = errors.New(`invalid or expired shop session`)
	ErrShopUsernameTaken        = errors.New(`shop username already exists`)
	ErrShopEmailTaken           = errors.New(`shop email already exists`)
	ErrShopRegistrationConflict = errors.New(`username or email already exists`)
	ErrUnauthorized             = errors.New(`authentication required`)
	ErrInvalidCredentials       = errors.New(`invalid credentials`)
	ErrInvalidShopName          = errors.New(`invalid shop name`)
	ErrInvalidJsonFormat        = errors.New("invalid json format")
	ErrInternalServer           = errors.New("internal server error")
)
