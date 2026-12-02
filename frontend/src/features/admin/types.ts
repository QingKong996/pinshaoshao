export type AccountStatus = "active" | "banned"
export type AccountList = "users" | "shops"
export type ProductStatus = "on_shelf" | "off_shelf"

export type AdminSession = {
  token: string
  username: string
}

export type AdminLoginRequest = {
  username: string
  password: string
}

export type TokenResponse = {
  token: string
}

export type PageQuery = {
  page: number
  page_size: number
  search?: string
  status?: AccountStatus
}

export type PageResult<T> = {
  items: T[]
  page: number
  page_size: number
  total: number
  total_pages: number
}

export type AdminUser = {
  id: number
  username: string
  email: string
  status: AccountStatus
  created_at: string
  updated_at: string
}

export type AdminShop = {
  id: number
  username: string
  name: string
  description: string
  email: string
  status: AccountStatus
  product_count: number
  on_shelf_product_count: number
  sku_count: number
  created_at: string
  updated_at: string
}

export type AdminCategory = {
  id: number
  name: string
  product_count: number
  created_at: string
  updated_at: string
}

export type AdminProduct = {
  id: number
  name: string
  description: string
  status: ProductStatus
  category_id: number | null
  category_name: string | null
  sku_count: number
  min_price_cents: number | null
  max_price_cents: number | null
  total_stock: number
  available_stock: number
  created_at: string
  updated_at: string
}

export type AdminProductQuery = {
  page: number
  page_size: number
  search?: string
  status?: ProductStatus
  category_id?: number
}

export type AdminInventoryItem = {
  sku_id: number
  product_id: number
  product_name: string
  product_status: ProductStatus
  category_id: number | null
  category_name: string | null
  specs: Record<string, string>
  price_cents: number
  total_stock: number
  frozen_stock: number
  available_stock: number
  is_enabled: boolean
  updated_at: string
}

export type AdminInventoryQuery = {
  page: number
  page_size: number
  search?: string
}
