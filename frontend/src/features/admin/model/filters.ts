import type {
  AccountStatus,
  AdminInventoryQuery,
  AdminProductQuery,
  PageQuery,
  ProductStatus,
} from "../types"

export const ALL = "all"

export type AccountStatusFilter = AccountStatus | typeof ALL
export type ProductStatusFilter = ProductStatus | typeof ALL

export function buildPageQuery({
  page,
  pageSize,
  search,
  status,
}: {
  page: number
  pageSize: number
  search: string
  status: AccountStatusFilter
}): PageQuery {
  const normalizedSearch = search.trim()
  return {
    page,
    page_size: pageSize,
    ...(normalizedSearch ? { search: normalizedSearch } : {}),
    ...(status !== ALL ? { status } : {}),
  }
}

export function buildProductQuery({
  page,
  pageSize,
  search,
  status,
  categoryID,
}: {
  page: number
  pageSize: number
  search: string
  status: ProductStatusFilter
  categoryID: string
}): AdminProductQuery {
  const normalizedSearch = search.trim()
  return {
    page,
    page_size: pageSize,
    ...(normalizedSearch ? { search: normalizedSearch } : {}),
    ...(status !== ALL ? { status } : {}),
    ...(categoryID !== ALL && Number.isInteger(Number(categoryID))
      ? { category_id: Number(categoryID) }
      : {}),
  }
}

export function buildInventoryQuery({
  page,
  pageSize,
  search,
}: {
  page: number
  pageSize: number
  search: string
}): AdminInventoryQuery {
  const normalizedSearch = search.trim()
  return {
    page,
    page_size: pageSize,
    ...(normalizedSearch ? { search: normalizedSearch } : {}),
  }
}
