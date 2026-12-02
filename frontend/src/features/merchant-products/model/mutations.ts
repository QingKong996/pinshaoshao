import {
  useMutation,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query"
import {
  createProductCategory,
  deleteProductCategory,
  updateProductCategory,
} from "../api/categories"
import { updateInventoryTotalStock } from "../api/inventory"
import {
  createProduct,
  deleteProduct,
  updateProduct,
  updateProductStatus,
} from "../api/products"
import {
  createProductSKU,
  deleteProductSKU,
  updateProductSKU,
} from "../api/skus"
import type {
  CatalogChanged,
  ProductCategoryInput,
  ProductInput,
  ProductSKUInput,
  ProductStatus,
} from "../types"
import { isInventoryVersionConflict } from "./errors"
import { productQueryKeys } from "./queries"

type UpdateProductVariables = {
  productID: number
  input: ProductInput
}

type CreateProductSKUVariables = {
  productID: number
  input: ProductSKUInput
}

type UpdateProductSKUVariables = CreateProductSKUVariables & {
  skuID: number
}

type DeleteProductSKUVariables = {
  productID: number
  skuID: number
}

type UpdateCategoryVariables = {
  categoryID: number
  input: ProductCategoryInput
}

type UpdateInventoryStockVariables = {
  skuID: number
  totalStock: number
  version: number
}

function invalidateProductData(
  queryClient: QueryClient,
  onCatalogChanged: CatalogChanged,
) {
  return Promise.all([
    // Prefix match also refreshes product detail and SKU queries.
    queryClient.invalidateQueries({
      queryKey: productQueryKeys.products(),
    }),
    queryClient.invalidateQueries({
      queryKey: productQueryKeys.categories(),
    }),
    queryClient.invalidateQueries({
      queryKey: productQueryKeys.inventory(),
    }),
    onCatalogChanged(),
  ])
}

function invalidateSKUData(
  queryClient: QueryClient,
  onCatalogChanged: CatalogChanged,
) {
  return Promise.all([
    queryClient.invalidateQueries({
      queryKey: productQueryKeys.products(),
    }),
    queryClient.invalidateQueries({
      queryKey: productQueryKeys.inventory(),
    }),
    onCatalogChanged(),
  ])
}

export function useCreateProduct(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ProductInput) => createProduct(input),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useUpdateProduct(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ productID, input }: UpdateProductVariables) =>
      updateProduct(productID, input),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useUpdateProductStatus(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ productID, status }: { productID: number; status: ProductStatus }) =>
      updateProductStatus(productID, status),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useDeleteProduct(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (productID: number) => deleteProduct(productID),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useCreateProductSKU(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ productID, input }: CreateProductSKUVariables) =>
      createProductSKU(productID, input),
    onSuccess: () => invalidateSKUData(queryClient, onCatalogChanged),
  })
}

export function useUpdateProductSKU(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ productID, skuID, input }: UpdateProductSKUVariables) =>
      updateProductSKU(productID, skuID, input),
    onSuccess: () => invalidateSKUData(queryClient, onCatalogChanged),
  })
}

export function useDeleteProductSKU(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ productID, skuID }: DeleteProductSKUVariables) =>
      deleteProductSKU(productID, skuID),
    onSuccess: () => invalidateSKUData(queryClient, onCatalogChanged),
  })
}

export function useCreateProductCategory(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: ProductCategoryInput) => createProductCategory(input),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useUpdateProductCategory(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ categoryID, input }: UpdateCategoryVariables) =>
      updateProductCategory(categoryID, input),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useDeleteProductCategory(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (categoryID: number) => deleteProductCategory(categoryID),
    onSuccess: () => invalidateProductData(queryClient, onCatalogChanged),
  })
}

export function useUpdateInventoryStock(onCatalogChanged: CatalogChanged) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      skuID,
      totalStock,
      version,
    }: UpdateInventoryStockVariables) =>
      updateInventoryTotalStock(skuID, totalStock, version),
    onError: (error) => {
      if (isInventoryVersionConflict(error)) {
        return queryClient.invalidateQueries({ queryKey: productQueryKeys.inventory() })
      }
    },
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({
          queryKey: productQueryKeys.inventory(),
        }),
        queryClient.invalidateQueries({
          queryKey: productQueryKeys.products(),
        }),
        onCatalogChanged(),
      ]),
  })
}
