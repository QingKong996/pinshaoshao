import { merchantApiClient } from "@/shared/api/client"
import type {
  Product,
  ProductInput,
  ProductListQuery,
  ProductListResult,
  ProductStatus,
} from "../types"

export async function listProducts(query: ProductListQuery) {
  const { data } = await merchantApiClient.get<ProductListResult>(
    "/merchant/products",
    { params: query },
  )
  return data
}

export async function getProduct(productID: number) {
  const { data } = await merchantApiClient.get<Product>(
    `/merchant/products/${productID}`,
  )
  return data
}

export async function createProduct(input: ProductInput) {
  const { data } = await merchantApiClient.post<Product>(
    "/merchant/products",
    input,
  )
  return data
}

export async function updateProduct(productID: number, input: ProductInput) {
  const { data } = await merchantApiClient.patch<Product>(
    `/merchant/products/${productID}`,
    input,
  )
  return data
}

export async function deleteProduct(productID: number) {
  await merchantApiClient.delete(`/merchant/products/${productID}`)
}

export async function updateProductStatus(productID: number, status: ProductStatus) {
  const { data } = await merchantApiClient.patch<Product>(
    `/merchant/products/${productID}/status`,
    { status },
  )
  return data
}
