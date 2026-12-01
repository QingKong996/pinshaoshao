package model

import "time"

type Admin struct {
	ID           int
	Username     string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type ListFilter struct {
	Search   string
	Status   string
	Page     int
	PageSize int
}

type ProductFilter struct {
	Search     string
	Status     string
	CategoryID *int
	Page       int
	PageSize   int
}

type InventoryFilter struct {
	Search   string
	Page     int
	PageSize int
}

type Page[T any] struct {
	Items    []T
	Page     int
	PageSize int
	Total    int64
}

type User struct {
	ID        int
	Username  string
	Email     string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Shop struct {
	ID                  int
	Username            string
	Name                string
	Description         string
	Email               string
	Status              string
	ProductCount        int64
	OnShelfProductCount int64
	SKUCount            int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Category struct {
	ID           int
	Name         string
	ProductCount int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Product struct {
	ID             int
	Name           string
	Description    string
	Status         string
	CategoryID     *int
	CategoryName   *string
	SKUCount       int64
	MinPriceCents  *int64
	MaxPriceCents  *int64
	TotalStock     int64
	AvailableStock int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type InventoryItem struct {
	SKUID          int
	ProductID      int
	ProductName    string
	ProductStatus  string
	CategoryID     *int
	CategoryName   *string
	Specs          map[string]string
	PriceCents     int64
	TotalStock     int
	FrozenStock    int
	AvailableStock int
	IsEnabled      bool
	UpdatedAt      time.Time
}
