import { adminApiClient } from "@/shared/api/client"
import type {
  AccountStatus,
  AdminCategory,
  AdminInventoryItem,
  AdminInventoryQuery,
  AdminLoginRequest,
  AdminProduct,
  AdminProductQuery,
  AdminShop,
  AdminUser,
  PageQuery,
  PageResult,
  TokenResponse,
} from "../types"

export async function adminLogin(body: AdminLoginRequest) {
  const { data } = await adminApiClient.post<TokenResponse>("/admin/login", body)
  return data
}

export async function adminLogout(token: string) {
  await adminApiClient.post("/admin/logout", undefined, {
    headers: { Authorization: `Bearer ${token}` },
  })
}

export async function listUsers(query: PageQuery) {
  const { data } = await adminApiClient.get<PageResult<AdminUser>>(
    "/admin/users",
    { params: query },
  )
  return data
}

export async function updateUserStatus(userID: number, status: AccountStatus) {
  await adminApiClient.patch(`/admin/users/${userID}/status`, { status })
}

export async function listShops(query: PageQuery) {
  const { data } = await adminApiClient.get<PageResult<AdminShop>>(
    "/admin/shops",
    { params: query },
  )
  return data
}

export async function getShop(shopID: number) {
  const { data } = await adminApiClient.get<AdminShop>(
    `/admin/shops/${shopID}`,
  )
  return data
}

export async function updateShopStatus(
  shopID: number,
  status: AccountStatus,
) {
  await adminApiClient.patch(`/admin/shops/${shopID}/status`, { status })
}

export async function listShopCategories(shopID: number) {
  const { data } = await adminApiClient.get<AdminCategory[]>(
    `/admin/shops/${shopID}/categories`,
  )
  return data
}

export async function listShopProducts(
  shopID: number,
  query: AdminProductQuery,
) {
  const { data } = await adminApiClient.get<PageResult<AdminProduct>>(
    `/admin/shops/${shopID}/products`,
    { params: query },
  )
  return data
}

export async function listShopInventory(
  shopID: number,
  query: AdminInventoryQuery,
) {
  const { data } = await adminApiClient.get<PageResult<AdminInventoryItem>>(
    `/admin/shops/${shopID}/inventory`,
    { params: query },
  )
  return data
}
