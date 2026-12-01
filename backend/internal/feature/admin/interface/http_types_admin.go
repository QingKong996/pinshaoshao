package interfaces

import "time"

type LoginRequest struct {
	Username string `json:"username" binding:"required,min=5,max=20" example:"admin01"`
	Password string `json:"password" binding:"required,min=8,max=128" example:"admin-password"`
}

type ListQuery struct {
	Page     *int   `form:"page" binding:"omitempty,min=1,max=1000000" example:"1"`
	PageSize *int   `form:"page_size" binding:"omitempty,min=1,max=100" example:"10"`
	Search   string `form:"search" binding:"omitempty,max=100" example:"alice"`
	Status   string `form:"status" binding:"omitempty,oneof=active banned" example:"active"`
}

type ProductListQuery struct {
	Page       *int   `form:"page" binding:"omitempty,min=1,max=1000000" example:"1"`
	PageSize   *int   `form:"page_size" binding:"omitempty,min=1,max=100" example:"10"`
	Search     string `form:"search" binding:"omitempty,max=100" example:"T-shirt"`
	Status     string `form:"status" binding:"omitempty,oneof=on_shelf off_shelf" example:"on_shelf"`
	CategoryID *int   `form:"category_id" binding:"omitempty,min=1" example:"2"`
}

type InventoryListQuery struct {
	Page     *int   `form:"page" binding:"omitempty,min=1,max=1000000" example:"1"`
	PageSize *int   `form:"page_size" binding:"omitempty,min=1,max=100" example:"10"`
	Search   string `form:"search" binding:"omitempty,max=100" example:"Black"`
}

type UpdateStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active banned" example:"banned"`
}

type UserResponse struct {
	ID        int       `json:"id" example:"1"`
	Username  string    `json:"username" example:"alice01"`
	Email     string    `json:"email" example:"alice@example.com"`
	Status    string    `json:"status" example:"active"`
	CreatedAt time.Time `json:"created_at" example:"2026-11-09T12:00:00Z"`
	UpdatedAt time.Time `json:"updated_at" example:"2026-11-09T12:00:00Z"`
}

type ShopResponse struct {
	ID                  int       `json:"id" example:"1"`
	Username            string    `json:"username" example:"shop01"`
	Name                string    `json:"name" example:"拼少少旗舰店"`
	Description         string    `json:"description" example:"店铺简介"`
	Email               string    `json:"email" example:"shop01@example.com"`
	Status              string    `json:"status" example:"active"`
	ProductCount        int64     `json:"product_count" example:"12"`
	OnShelfProductCount int64     `json:"on_shelf_product_count" example:"8"`
	SKUCount            int64     `json:"sku_count" example:"36"`
	CreatedAt           time.Time `json:"created_at" example:"2026-11-09T12:00:00Z"`
	UpdatedAt           time.Time `json:"updated_at" example:"2026-11-09T12:00:00Z"`
}

type CategoryResponse struct {
	ID           int       `json:"id" example:"2"`
	Name         string    `json:"name" example:"服饰"`
	ProductCount int64     `json:"product_count" example:"5"`
	CreatedAt    time.Time `json:"created_at" example:"2026-11-09T12:00:00Z"`
	UpdatedAt    time.Time `json:"updated_at" example:"2026-11-09T12:00:00Z"`
}

type AdminProductResponse struct {
	ID             int       `json:"id" example:"1"`
	Name           string    `json:"name" example:"纯棉T恤"`
	Description    string    `json:"description" example:"柔软透气的纯棉T恤"`
	Status         string    `json:"status" example:"on_shelf"`
	CategoryID     *int      `json:"category_id" example:"2"`
	CategoryName   *string   `json:"category_name" example:"服饰"`
	SKUCount       int64     `json:"sku_count" example:"3"`
	MinPriceCents  *int64    `json:"min_price_cents" example:"1999"`
	MaxPriceCents  *int64    `json:"max_price_cents" example:"2999"`
	TotalStock     int64     `json:"total_stock" example:"120"`
	AvailableStock int64     `json:"available_stock" example:"105"`
	CreatedAt      time.Time `json:"created_at" example:"2026-11-09T12:00:00Z"`
	UpdatedAt      time.Time `json:"updated_at" example:"2026-11-09T12:00:00Z"`
}

type AdminInventoryItemResponse struct {
	SKUID          int               `json:"sku_id" example:"5"`
	ProductID      int               `json:"product_id" example:"1"`
	ProductName    string            `json:"product_name" example:"纯棉T恤"`
	ProductStatus  string            `json:"product_status" example:"on_shelf"`
	CategoryID     *int              `json:"category_id" example:"2"`
	CategoryName   *string           `json:"category_name" example:"服饰"`
	Specs          map[string]string `json:"specs"`
	PriceCents     int64             `json:"price_cents" example:"1999"`
	TotalStock     int               `json:"total_stock" example:"50"`
	FrozenStock    int               `json:"frozen_stock" example:"5"`
	AvailableStock int               `json:"available_stock" example:"45"`
	IsEnabled      bool              `json:"is_enabled" example:"true"`
	UpdatedAt      time.Time         `json:"updated_at" example:"2026-11-09T12:00:00Z"`
}
