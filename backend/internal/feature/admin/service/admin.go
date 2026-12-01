package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"pinshaoshao/internal/feature/admin/apperr"
	"pinshaoshao/internal/feature/admin/model"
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
	GetAdminByUsername(ctx context.Context, username string) (*model.Admin, error)
	GetAdminBySessionTokenHash(ctx context.Context, tokenHash []byte) (*model.Admin, error)
	CreateAdmin(ctx context.Context, admin *model.Admin) (bool, error)
	CreateSession(ctx context.Context, admin *model.Admin, tokenHash []byte) error
	DeleteSessionByTokenHash(ctx context.Context, tokenHash []byte) error
	ListUsers(ctx context.Context, filter model.ListFilter) ([]model.User, int64, error)
	ListShops(ctx context.Context, filter model.ListFilter) ([]model.Shop, int64, error)
	GetShop(ctx context.Context, shopID int) (*model.Shop, error)
	ListShopCategories(ctx context.Context, shopID int) ([]model.Category, error)
	ListShopProducts(ctx context.Context, shopID int, filter model.ProductFilter) ([]model.Product, int64, error)
	ListShopInventory(ctx context.Context, shopID int, filter model.InventoryFilter) ([]model.InventoryItem, int64, error)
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
		return fmt.Errorf("service.Register: %w", apperr.ErrInvalidAdminUsername)
	}
	if length := utf8.RuneCountInString(password); length < minAdminPasswordLength ||
		length > maxAdminPasswordLength {
		return fmt.Errorf("service.Register: %w", apperr.ErrInvalidAdminPassword)
	}
	passwordHash, err := security.HashPassword(password)
	if err != nil {
		return fmt.Errorf("service.Register: hash password: %w", err)
	}
	created, err := s.repository.CreateAdmin(ctx, &model.Admin{
		Username:     username,
		PasswordHash: passwordHash,
	})
	if err != nil {
		return fmt.Errorf("service.Register: %w", err)
	}
	if !created {
		return fmt.Errorf("service.Register: %w", apperr.ErrAdminUsernameTaken)
	}
	return nil
}

func (s *AdminService) Login(ctx context.Context, username string, password string) (string, error) {
	admin, err := s.repository.GetAdminByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, apperr.ErrAdminNotFound) {
			security.DummyVerify(password)
			return "", fmt.Errorf("service.Login: %w", apperr.ErrInvalidCredentials)
		}
		return "", fmt.Errorf("service.Login: get admin: %w", err)
	}

	ok, err := security.VerifyPassword(password, admin.PasswordHash)
	if err != nil {
		return "", fmt.Errorf("service.Login: verify password: %w", apperr.ErrInvalidCredentials)
	}
	if !ok {
		return "", fmt.Errorf("service.Login: %w", apperr.ErrInvalidCredentials)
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

func (s *AdminService) Authenticate(ctx context.Context, token string) (*model.Admin, error) {
	if token == "" {
		return nil, fmt.Errorf("service.Authenticate: %w", apperr.ErrUnauthorized)
	}

	admin, err := s.repository.GetAdminBySessionTokenHash(ctx, security.HashSessionToken(token))
	if err != nil {
		return nil, fmt.Errorf("service.Authenticate: %w", err)
	}
	return admin, nil
}

func (s *AdminService) Logout(ctx context.Context, token string) error {
	if token == "" {
		return fmt.Errorf("service.Logout: %w", apperr.ErrUnauthorized)
	}
	if err := s.repository.DeleteSessionByTokenHash(ctx, security.HashSessionToken(token)); err != nil {
		return fmt.Errorf("service.Logout: %w", err)
	}
	return nil
}

func (s *AdminService) ListUsers(ctx context.Context, filter model.ListFilter) (*model.Page[model.User], error) {
	normalized, err := normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListUsers(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListUsers: %w", err)
	}
	return newPage(items, normalized, total), nil
}

func (s *AdminService) UpdateUserStatus(ctx context.Context, userID int, status string) error {
	if status != "active" && status != "banned" {
		return apperr.ErrInvalidStatus
	}
	found, err := s.users.SetStatusForAdmin(ctx, userID, status)
	if err != nil {
		return fmt.Errorf("service.UpdateUserStatus: %w", err)
	}
	if !found {
		return apperr.ErrUserNotFound
	}
	return nil
}

func (s *AdminService) ListShops(ctx context.Context, filter model.ListFilter) (*model.Page[model.Shop], error) {
	normalized, err := normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListShops(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListShops: %w", err)
	}
	return newPage(items, normalized, total), nil
}

func (s *AdminService) GetShop(ctx context.Context, shopID int) (*model.Shop, error) {
	shop, err := s.repository.GetShop(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.GetShop: %w", err)
	}
	return shop, nil
}

func (s *AdminService) UpdateShopStatus(ctx context.Context, shopID int, status string) error {
	if status != "active" && status != "banned" {
		return apperr.ErrInvalidStatus
	}
	found, err := s.shops.SetStatusForAdmin(ctx, shopID, status)
	if err != nil {
		return fmt.Errorf("service.UpdateShopStatus: %w", err)
	}
	if !found {
		return apperr.ErrShopNotFound
	}
	return nil
}

func (s *AdminService) ListShopCategories(ctx context.Context, shopID int) ([]model.Category, error) {
	categories, err := s.repository.ListShopCategories(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopCategories: %w", err)
	}
	return categories, nil
}

func (s *AdminService) ListShopProducts(
	ctx context.Context,
	shopID int,
	filter model.ProductFilter,
) (*model.Page[model.Product], error) {
	normalized, err := normalizeProductFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListShopProducts(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopProducts: %w", err)
	}
	return newPage(items, model.ListFilter{
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
	}, total), nil
}

func (s *AdminService) ListShopInventory(
	ctx context.Context,
	shopID int,
	filter model.InventoryFilter,
) (*model.Page[model.InventoryItem], error) {
	normalized, err := normalizeInventoryFilter(filter)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repository.ListShopInventory(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListShopInventory: %w", err)
	}
	return newPage(items, model.ListFilter{
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
	}, total), nil
}

func normalizeListFilter(filter model.ListFilter) (model.ListFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return model.ListFilter{}, err
	}
	if filter.Status != "" && filter.Status != "active" && filter.Status != "banned" {
		return model.ListFilter{}, apperr.ErrInvalidListQuery
	}
	filter.Page = page
	filter.PageSize = pageSize
	filter.Search = search
	return filter, nil
}

func normalizeProductFilter(filter model.ProductFilter) (model.ProductFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return model.ProductFilter{}, err
	}
	if filter.Status != "" && filter.Status != "on_shelf" && filter.Status != "off_shelf" {
		return model.ProductFilter{}, apperr.ErrInvalidListQuery
	}
	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return model.ProductFilter{}, apperr.ErrInvalidListQuery
	}
	filter.Page = page
	filter.PageSize = pageSize
	filter.Search = search
	return filter, nil
}

func normalizeInventoryFilter(filter model.InventoryFilter) (model.InventoryFilter, error) {
	page, pageSize, search, err := normalizePagination(filter.Page, filter.PageSize, filter.Search)
	if err != nil {
		return model.InventoryFilter{}, err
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
		return 0, 0, "", apperr.ErrInvalidListQuery
	}

	search = strings.TrimSpace(search)
	if utf8.RuneCountInString(search) > maxSearchLength {
		return 0, 0, "", apperr.ErrInvalidListQuery
	}
	return page, pageSize, search, nil
}

func newPage[T any](items []T, filter model.ListFilter, total int64) *model.Page[T] {
	return &model.Page[T]{
		Items:    items,
		Page:     filter.Page,
		PageSize: filter.PageSize,
		Total:    total,
	}
}
