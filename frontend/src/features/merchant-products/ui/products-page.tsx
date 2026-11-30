import { useCallback, useState } from "react"
import type { OnChangeFn, SortingState } from "@tanstack/react-table"
import { AlertCircle, Plus } from "lucide-react"
import { useTranslation } from "react-i18next"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { ProductFormDialog } from "./product-form-dialog"
import { ProductsFilters } from "./products-filters"
import { ProductsTable } from "./products-table"
import { TablePagination } from "@/shared/ui/table-pagination"
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"
import { Card } from "@/shared/ui/card"
import type {
  CatalogChanged,
  Product,
  ProductSort,
  SortOrder,
} from "../types"
import {
  useDeleteProduct,
  useUpdateProduct,
} from "../model/mutations"
import { describeConsoleError } from "../model/errors"
import { useProducts, useProductCategories } from "../model/queries"
import {
  ALL,
  buildProductListQuery,
  DEFAULT_ORDER,
  DEFAULT_SORT,
  type StatusFilter,
} from "../model/filters"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { useDebouncedValue } from "@/shared/hooks/use-debounced-value"

const DEFAULT_PAGE_SIZE = 10
const EMPTY_PRODUCTS: Product[] = []

type ProductFormState = {
  open: boolean
  product: Product | null
}

export default function MerchantConsoleProductsPage({
  productHref,
  onCatalogChanged,
}: {
  productHref: (productID: number) => string
  onCatalogChanged: CatalogChanged
}) {
  const { t } = useTranslation("console")
  useDocumentTitle(t("documentTitle.products"))

  const [search, setSearch] = useState("")
  const [statusFilter, setStatusFilter] = useState<StatusFilter>(ALL)
  const [categoryFilter, setCategoryFilter] = useState(ALL)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState<number>(DEFAULT_PAGE_SIZE)
  const [sorting, setSorting] = useState<SortingState>([
    { id: DEFAULT_SORT, desc: DEFAULT_ORDER === "desc" },
  ])
  const [form, setForm] = useState<ProductFormState>({
    open: false,
    product: null,
  })
  const [shelfStatusTarget, setShelfStatusTarget] =
    useState<Product | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Product | null>(null)

  const debouncedSearch = useDebouncedValue(search, 300)
  const activeSort = sorting[0]
  const sort = (activeSort?.id ?? DEFAULT_SORT) as ProductSort
  const order: SortOrder = activeSort
    ? activeSort.desc
      ? "desc"
      : "asc"
    : DEFAULT_ORDER
  const products = useProducts(
    buildProductListQuery({
      page,
      pageSize,
      sort,
      order,
      search: debouncedSearch,
      statusFilter,
      categoryFilter,
    }),
  )
  const categories = useProductCategories()
  const updateProductMutation = useUpdateProduct(onCatalogChanged)
  const deleteProductMutation = useDeleteProduct(onCatalogChanged)

  const actionError =
    updateProductMutation.error ?? deleteProductMutation.error

  const items = products.data?.items ?? EMPTY_PRODUCTS
  const total = products.data?.total ?? 0
  const totalPages = products.data?.total_pages ?? 0
  const hasFilters =
    debouncedSearch.trim() !== "" ||
    statusFilter !== ALL ||
    categoryFilter !== ALL

  function changeSearch(nextSearch: string) {
    setSearch(nextSearch)
    setPage(1)
  }

  function changeStatusFilter(nextStatus: StatusFilter) {
    setStatusFilter(nextStatus)
    setPage(1)
  }

  function changeCategoryFilter(nextCategory: string) {
    setCategoryFilter(nextCategory)
    setPage(1)
  }

  const changeSorting: OnChangeFn<SortingState> = (updater) => {
    setSorting(updater)
    setPage(1)
  }

  function changePageSize(nextPageSize: number) {
    setPageSize(nextPageSize)
    setPage(1)
  }

  function openCreateDialog() {
    setForm({ open: true, product: null })
  }

  const openEditDialog = useCallback((product: Product) => {
    setForm({ open: true, product })
  }, [])

  function goToPreviousPageIfLastItem() {
    if (items.length === 1 && page > 1) {
      setPage(page - 1)
    }
  }

  function confirmShelfStatusChange() {
    if (!shelfStatusTarget) {
      return
    }

    const willBeOnShelf = shelfStatusTarget.status === "off_shelf"
    updateProductMutation.mutate(
      {
        productID: shelfStatusTarget.id,
        input: {
          name: shelfStatusTarget.name,
          description: shelfStatusTarget.description,
          category_id: shelfStatusTarget.category_id,
          status: willBeOnShelf ? "on_shelf" : "off_shelf",
        },
      },
      {
        onSuccess: () => {
          if (statusFilter !== ALL) {
            goToPreviousPageIfLastItem()
          }
        },
        onSettled: () => setShelfStatusTarget(null),
      },
    )
  }

  const openShelfStatusDialog = useCallback((product: Product) => {
    setShelfStatusTarget(product)
  }, [])

  function confirmDelete() {
    if (!deleteTarget) {
      return
    }
    deleteProductMutation.mutate(deleteTarget.id, {
      onSuccess: () => {
        goToPreviousPageIfLastItem()
      },
      onSettled: () => setDeleteTarget(null),
    })
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("products.title")}
        actions={
          <Button onClick={openCreateDialog}>
            <Plus aria-hidden />
            {t("products.new")}
          </Button>
        }
      />

      {products.error && !products.data ? (
        <QueryError
          title={t("common.loadError")}
          description={describeConsoleError(products.error, t)}
          retryLabel={t("common.retry")}
          onRetry={products.refetch}
        />
      ) : (
        <Card className="gap-0 overflow-hidden p-0">
          <ProductsFilters
            search={search}
            onSearchChange={changeSearch}
            statusFilter={statusFilter}
            onStatusFilterChange={changeStatusFilter}
            categoryFilter={categoryFilter}
            onCategoryFilterChange={changeCategoryFilter}
            categories={categories.data ?? []}
          />

          {products.error ? (
            <div className="px-4 pt-4">
              <QueryError
                title={t("common.loadError")}
                description={describeConsoleError(products.error, t)}
                retryLabel={t("common.retry")}
                onRetry={products.refetch}
              />
            </div>
          ) : null}

          {actionError ? (
            <div className="px-4 pt-4">
              <Alert variant="destructive">
                <AlertCircle aria-hidden />
                <AlertTitle>{t("common.actionError")}</AlertTitle>
                <AlertDescription>
                  {describeConsoleError(actionError, t)}
                </AlertDescription>
              </Alert>
            </div>
          ) : null}

          <ProductsTable
            products={items}
            isPending={products.isPending}
            isCatalogEmpty={!hasFilters && total === 0}
            sorting={sorting}
            onSortingChange={changeSorting}
            productHref={productHref}
            onEdit={openEditDialog}
            onToggleShelfStatus={openShelfStatusDialog}
            onDelete={setDeleteTarget}
          />

          <TablePagination
            page={page}
            pageSize={pageSize}
            total={total}
            totalPages={totalPages}
            onPageChange={setPage}
            onPageSizeChange={changePageSize}
          />
        </Card>
      )}

      <ProductFormDialog
        onCatalogChanged={onCatalogChanged}
        open={form.open}
        onOpenChange={(open) =>
          setForm((current) => ({ ...current, open }))
        }
        product={form.product ?? undefined}
        categories={categories.data ?? []}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        title={t("products.deleteDialog.title")}
        description={t("products.deleteDialog.description", {
          name: deleteTarget?.name ?? "",
        })}
        cancelLabel={t("common.cancel")}
        confirmLabel={t("products.deleteDialog.confirm")}
        confirmVariant="destructive"
        isPending={deleteProductMutation.isPending}
        onClose={() => setDeleteTarget(null)}
        onConfirm={confirmDelete}
      />

      <ConfirmDialog
        open={shelfStatusTarget !== null}
        title={t(
          `products.shelfStatusDialog.${shelfStatusTarget?.status === "on_shelf" ? "takeOff" : "putOn"}.title`,
          { name: shelfStatusTarget?.name ?? "" },
        )}
        description={t(
          `products.shelfStatusDialog.${shelfStatusTarget?.status === "on_shelf" ? "takeOff" : "putOn"}.description`,
        )}
        cancelLabel={t("common.cancel")}
        confirmLabel={t(
          `products.shelfStatusDialog.${shelfStatusTarget?.status === "on_shelf" ? "takeOff" : "putOn"}.confirm`,
        )}
        isPending={updateProductMutation.isPending}
        onClose={() => setShelfStatusTarget(null)}
        onConfirm={confirmShelfStatusChange}
      />
    </div>
  )
}
