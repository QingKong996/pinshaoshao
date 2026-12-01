import { keepPreviousData, useQuery } from "@tanstack/react-query"
import {
  getShop,
  listShopCategories,
  listShopInventory,
  listShopProducts,
  listShops,
  listUsers,
} from "../api/admin"
import type {
  AdminInventoryQuery,
  AdminProductQuery,
  PageQuery,
} from "../types"

export const adminQueryKeys = {
  users: () => ["admin", "users"] as const,
  userList: (query: PageQuery) =>
    [...adminQueryKeys.users(), "list", query] as const,
  shops: () => ["admin", "shops"] as const,
  shopList: (query: PageQuery) =>
    [...adminQueryKeys.shops(), "list", query] as const,
  shop: (shopID: number) => [...adminQueryKeys.shops(), shopID] as const,
  categories: (shopID: number) =>
    [...adminQueryKeys.shop(shopID), "categories"] as const,
  products: (shopID: number) =>
    [...adminQueryKeys.shop(shopID), "products"] as const,
  productList: (shopID: number, query: AdminProductQuery) =>
    [...adminQueryKeys.products(shopID), query] as const,
  inventory: (shopID: number) =>
    [...adminQueryKeys.shop(shopID), "inventory"] as const,
  inventoryList: (shopID: number, query: AdminInventoryQuery) =>
    [...adminQueryKeys.inventory(shopID), query] as const,
}

export function useAdminUsers(query: PageQuery) {
  return useQuery({
    queryKey: adminQueryKeys.userList(query),
    queryFn: () => listUsers(query),
    placeholderData: keepPreviousData,
  })
}

export function useAdminShops(query: PageQuery) {
  return useQuery({
    queryKey: adminQueryKeys.shopList(query),
    queryFn: () => listShops(query),
    placeholderData: keepPreviousData,
  })
}

export function useAdminShop(shopID: number) {
  return useQuery({
    queryKey: adminQueryKeys.shop(shopID),
    queryFn: () => getShop(shopID),
    enabled: Number.isInteger(shopID) && shopID > 0,
  })
}

export function useAdminShopCategories(shopID: number) {
  return useQuery({
    queryKey: adminQueryKeys.categories(shopID),
    queryFn: () => listShopCategories(shopID),
    enabled: Number.isInteger(shopID) && shopID > 0,
  })
}

export function useAdminShopProducts(
  shopID: number,
  query: AdminProductQuery,
) {
  return useQuery({
    queryKey: adminQueryKeys.productList(shopID, query),
    queryFn: () => listShopProducts(shopID, query),
    placeholderData: keepPreviousData,
    enabled: Number.isInteger(shopID) && shopID > 0,
  })
}

export function useAdminShopInventory(
  shopID: number,
  query: AdminInventoryQuery,
) {
  return useQuery({
    queryKey: adminQueryKeys.inventoryList(shopID, query),
    queryFn: () => listShopInventory(shopID, query),
    placeholderData: keepPreviousData,
    enabled: Number.isInteger(shopID) && shopID > 0,
  })
}
