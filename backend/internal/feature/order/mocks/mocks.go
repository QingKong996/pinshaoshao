// Package mocks provides generated gomock test doubles for order interfaces.
package mocks

//go:generate go tool mockgen -source=../application/order.go -destination=mock_order_repository.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_order.go -destination=mock_order_service.go -package=mocks
