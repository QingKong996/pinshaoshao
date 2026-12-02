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
  AccountList,
  AdminInventoryQuery,
  AdminProductQuery,
  AdminShop,
  AdminUser,
  PageQuery,
  PageResult,
} from "../types"

export const adminQueryKeys = {
  accounts: (list: AccountList) => ["admin", list] as const,
  accountList: (list: AccountList, query: PageQuery) =>
    [...adminQueryKeys.accounts(list), "list", query] as const,
  shop: (shopID: number) => [...adminQueryKeys.accounts("shops"), shopID] as const,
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

export function useAdminAccounts(list: AccountList, query: PageQuery) {
  return useQuery<PageResult<AdminUser | AdminShop>>({
    queryKey: adminQueryKeys.accountList(list, query),
    queryFn: () => list === "users" ? listUsers(query) : listShops(query),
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
