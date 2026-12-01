// Package mocks provides generated gomock test doubles for shop interfaces.
package mocks

//go:generate go tool mockgen -source=../application/shop.go -destination=mock_shop_repository.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_shop.go -destination=mock_shop_service.go -package=mocks
