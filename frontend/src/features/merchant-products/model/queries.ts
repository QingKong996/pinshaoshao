import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { listProductCategories } from "../api/categories"
import { listInventory } from "../api/inventory"
import { getProduct, listProducts } from "../api/products"
import { listProductSKUs } from "../api/skus"
import type { ProductListQuery } from "../types"

export const productQueryKeys = {
  products: () => ["merchant", "products"] as const,
  productList: (query: ProductListQuery) =>
    [...productQueryKeys.products(), "list", query] as const,
  product: (productID: number) =>
    [...productQueryKeys.products(), productID] as const,
  productSKUs: (productID: number) =>
    [...productQueryKeys.product(productID), "skus"] as const,
  categories: () => ["merchant", "categories"] as const,
  inventory: () => ["merchant", "inventory"] as const,
}

export function useProducts(query: ProductListQuery) {
  return useQuery({
    queryKey: productQueryKeys.productList(query),
    queryFn: () => listProducts(query),
    placeholderData: keepPreviousData,
  })
}

export function useProduct(productID: number) {
  return useQuery({
    queryKey: productQueryKeys.product(productID),
    queryFn: () => getProduct(productID),
    enabled: Number.isInteger(productID) && productID > 0,
  })
}

export function useProductCategories(enabled = true) {
  return useQuery({
    queryKey: productQueryKeys.categories(),
    queryFn: listProductCategories,
    enabled,
  })
}

export function useProductSKUs(productID: number) {
  return useQuery({
    queryKey: productQueryKeys.productSKUs(productID),
    queryFn: () => listProductSKUs(productID),
    enabled: Number.isInteger(productID) && productID > 0,
  })
}

export function useInventory() {
  return useQuery({
    queryKey: productQueryKeys.inventory(),
    queryFn: listInventory,
  })
}
