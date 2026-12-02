package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"pinshaoshao/internal/feature/admin/domain"

	"pinshaoshao/internal/security"
)

const (
	defaultPageSize        = 10
	maxPageSize            = 100
	maxPage                = 1_000_000
	maxSearchLength        = 100
	minAdminUsernameLength = 5
	maxAdminUsernameLength = 20
	minAdminPasswordLength = 8
	maxAdminPasswordLength = 128
)

type AdminRepository interface {
	GetAdminByUsername(ctx context.Context, username string) (*domain.Admin, error)
	GetAdminBySessionTokenHash(ctx context.Context, tokenHash []byte) (*domain.Admin, error)
	CreateAdmin(ctx context.Context, admin *domain.Admin) (bool, error)
	CreateSession(ctx context.Context, admin *domain.Admin, tokenHash []byte) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error
	ListUsers(ctx context.Context, filter ListFilter) ([]User, int64, error)
	ListShops(ctx context.Context, filter ListFilter) ([]Shop, int64, error)
	GetShop(ctx context.Context, shopID int) (*Shop, error)
	ListShopCategories(ctx context.Context, shopID int) ([]Category, error)
	ListShopProducts(ctx context.Context, shopID int, filter ProductFilter) ([]Product, int64, error)
	ListShopInventory(ctx context.Context, shopID int, filter InventoryFilter) ([]InventoryItem, int64, error)
}

type UserStatusManager interface {
	SetStatusForAdmin(ctx context.Context, userID int, status string) (bool, error)
}

type ShopStatusManager interface {
	SetStatusForAdmin(ctx context.Context, shopID int, status string) (bool, error)
}

type AdminService struct {
	repository AdminRepository
	users      UserStatusManager
	shops      ShopStatusManager
}

func NewAdminService(
	repository AdminRepository,
	users UserStatusManager,
	shops ShopStatusManager,
) *AdminService {
	return &AdminService{
		repository: repository,
		users:      users,
		shops:      shops,
	}
}

func (s *AdminService) Register(ctx context.Context, username string, password string) error {
	username = strings.TrimSpace(username)
	if length := utf8.RuneCountInString(username); length < minAdminUsernameLength ||
		length > maxAdminUsernameLength {
		return fmt.Errorf("service.Register: %w", domain.ErrInvalidAdminUsername)
	}
	if length := utf8.RuneCountInString(password); length < minAdminPasswordLength ||
		length > maxAdminPasswordLength {
		return fmt.Errorf("service.Register: %w", domain.ErrInvalidAdminPassword)
	}
	passwordHash, err := security.HashPassword(password)
	if err != nil {
		return fmt.Errorf("service.Register: hash password: %w", err)
	}
	created, err := s.repository.CreateAdmin(ctx, &domain.Admin{
		Username:     username,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return fmt.Errorf("service.Register: %w", err)
	}
	if !created {
		return fmt.Errorf("service.Register: %w", domain.ErrAdminUsernameTaken)
	}
	return nil
}

func (s *AdminService) Login(ctx context.Context, username string, password string) (string, error) {
	admin, err := s.repository.GetAdminByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, domain.ErrAdminNotFound) {
			security.DummyVerify(password)
			return "", fmt.Errorf("service.Login: %w", domain.ErrInvalidCredentials)
		}
		return "", fmt.Errorf("service.Login: get admin: %w", err)
	}

	ok, err := security.VerifyPassword(password, admin.PasswordHash)
	if err != nil {
		return "", fmt.Errorf("service.Login: verify password: %w", domain.ErrInvalidCredentials)
	}
	if !ok {
		return "", fmt.Errorf("service.Login: %w", domain.ErrInvalidCredentials)
	}

	token, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return "", fmt.Errorf("service.Login: generate session token: %w", err)
	}
	if err := s.repository.CreateSession(ctx, admin, tokenHash); err != nil {
		return "", fmt.Errorf("service.Login: create session: %w", err)
	}
	return token, nil
}

func (s *AdminService) Authenticate(ctx context.Context, token string) (*domain.Admin, error) {
	if token == "" {
		return nil, fmt.Errorf("service.Authenticate: %w", domain.ErrUnauthorized)
	}

	admin, err := s.repository.GetAdminBySessionTokenHash(ctx, security.HashSessionToken(token))
	if err != nil {
		return nil, fmt.Errorf("service.Authenticate: %w", err)
	}
	return admin, nil
}

func (s *AdminService) Logout(ctx context.Context, token string) error {
	if token == "" {
		return fmt.Errorf("service.Logout: %w", domain.ErrUnauthorized)
	}
	if err := s.repository.DeleteSessionByTokenHash(ctx, security.HashSessionToken(token)); err != nil {
		return fmt.Errorf("service.Logout: %w", err)
	}
	return nil
}

func (s *AdminService) ListUsers(ctx context.Context, filter ListFilter) (*Page[User], error) {
	return listAccounts(ctx, filter, "service.ListUsers", s.repository.ListUsers)
}

func (s *AdminService) UpdateUserStatus(ctx context.Context, userID int, status string) error {
	return updateAccountStatus(ctx, userID, status, "service.UpdateUserStatus", domain.ErrUserNotFound, s.users)
}

func (s *AdminService) ListShops(ctx context.Context, filter ListFilter) (*Page[Shop], error) {
	return listAccounts(ctx, filter, "service.ListShops", s.repository.ListShops)
}

func listAccounts[T any](
	ctx context.Context, filter ListFilter, operation string,
	list func(context.Context, ListFilter) ([]T, int64, error),
) (*Page[T], error) {
	normalized, err := normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := list(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", operation, err)
	}
	return newPage(items, normalized, total), nil
}

func (s *AdminService) GetShop(ctx context.Context, shopID int) (*Shop, error) {
	shop, err := s.repository.GetShop(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.GetShop: %w", err)
	}
	return shop, nil
}

func (s *AdminService) UpdateShopStatus(ctx context.Context, shopID int, status string) error {
	return updateAccountStatus(ctx, shopID, status, "service.UpdateShopStatus", domain.ErrShopNotFound, s.shops)
}

func updateAccountStatus(
	ctx context.Context, id int, status, operation string, notFound error,
	accounts interface {
		SetStatusForAdmin(context.Context, int, string) (bool, error)
	},
) error {
	if status != "active" && status != "banned" {
		return domain.ErrInvalidStatus
	}
	found, err := accounts.SetStatusForAdmin(ctx, id, status)
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if !found {
		return notFound
	}
	return nil
}

func (s *AdminService) ListShopCategories(ctx context.Context, shopID int) ([]Category, error) {
	categories, err := s.repository.ListShopCategories(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopCategories: %w", err)
	}
	return categories, nil
}

func (s *AdminService) ListShopProducts(
	ctx context.Context,
	shopID int,
	filter ProductFilter,
) (*Page[Product], error) {
	normalized, err := normalizeProductFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListShopProducts(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopProducts: %w", err)
	}
	return newPage(items, ListFilter{
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
	}, total), nil
}

func (s *AdminService) ListShopInventory(
	ctx context.Context,
	shopID int,
	filter InventoryFilter,
) (*Page[InventoryItem], error) {
	normalized, err := normalizeInventoryFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListShopInventory(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopInventory: %w", err)
	}
	return newPage(items, ListFilter{
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
	}, total), nil
}

func normalizeListFilter(filter ListFilter) (ListFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return ListFilter{}, err
	}
	if filter.Status != "" && filter.Status != "active" && filter.Status != "banned" {
		return ListFilter{}, domain.ErrInvalidListQuery
	}
	filter.Page = page
	filter.PageSize = pageSize
	filter.Search = search
	return filter, nil
}

func normalizeProductFilter(filter ProductFilter) (ProductFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return ProductFilter{}, err
	}
	if filter.Status != "" && filter.Status != "on_shelf" && filter.Status != "off_shelf" {
		return ProductFilter{}, domain.ErrInvalidListQuery
	}
	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return ProductFilter{}, domain.ErrInvalidListQuery
	}
	filter.Page = page
	filter.PageSize = pageSize
	filter.Search = search
	return filter, nil
}

func normalizeInventoryFilter(filter InventoryFilter) (InventoryFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return InventoryFilter{}, err
	}
	filter.Page = page
	filter.PageSize = pageSize
	filter.Search = search
	return filter, nil
}

func normalizePagination(page int, pageSize int, search string) (int, int, string, error) {
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = defaultPageSize
	}
	if page < 1 || page > maxPage || pageSize < 1 || pageSize > maxPageSize {
		return 0, 0, "", domain.ErrInvalidListQuery
	}

	search = strings.TrimSpace(search)
	if utf8.RuneCountInString(search) > maxSearchLength {
		return 0, 0, "", domain.ErrInvalidListQuery
	}
	return page, pageSize, search, nil
}

func newPage[T any](items []T, filter ListFilter, total int64) *Page[T] {
	return &Page[T]{
		Items:    items,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Total:    total,
	}
}
