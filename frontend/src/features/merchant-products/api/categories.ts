import { merchantApiClient } from "@/shared/api/client"
import type { ProductCategory, ProductCategoryInput } from "../types"

export async function listProductCategories() {
  const { data } = await merchantApiClient.get<ProductCategory[]>(
    "/merchant/categories",
  )
  return data
}

export async function createProductCategory(input: ProductCategoryInput) {
  const { data } = await merchantApiClient.post<ProductCategory>(
    "/merchant/categories",
    input,
  )
  return data
}

export async function updateProductCategory(
  categoryID: number,
  input: ProductCategoryInput,
) {
  const { data } = await merchantApiClient.patch<ProductCategory>(
    `/merchant/categories/${categoryID}`,
    input,
  )
  return data
}

export async function deleteProductCategory(categoryID: number) {
  await merchantApiClient.delete(`/merchant/categories/${categoryID}`)
}
