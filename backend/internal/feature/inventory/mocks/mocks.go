// Package mocks provides generated gomock test doubles for inventory interfaces.
package mocks

//go:generate go tool mockgen -source=../application/inventory.go -destination=mock_inventory_repository.go -package=mocks
//go:generate go tool mockgen -source=../interface/http_inventory.go -destination=mock_inventory_service.go -package=mocks
