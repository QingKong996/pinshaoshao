import { merchantApiClient } from "@/shared/api/client"
import type { ProductSKU, ProductSKUInput } from "../types"

export async function listProductSKUs(productID: number) {
  const { data } = await merchantApiClient.get<ProductSKU[]>(
    `/merchant/products/${productID}/skus`,
  )
  return data
}

export async function createProductSKU(
  productID: number,
  input: ProductSKUInput,
) {
  const { data } = await merchantApiClient.post<ProductSKU>(
    `/merchant/products/${productID}/skus`,
    input,
  )
  return data
}

export async function updateProductSKU(
  productID: number,
  skuID: number,
  input: ProductSKUInput,
) {
  const { data } = await merchantApiClient.patch<ProductSKU>(
    `/merchant/products/${productID}/skus/${skuID}`,
    input,
  )
  return data
}

export async function deleteProductSKU(productID: number, skuID: number) {
  await merchantApiClient.delete(
    `/merchant/products/${productID}/skus/${skuID}`,
  )
}
