import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { formatDateTimeSeconds, formatPriceRange } from "@/shared/lib/format"
import { useDebouncedValue } from "@/shared/hooks/use-debounced-value"
import { Card } from "@/shared/ui/card"
import { DataTable } from "@/shared/ui/data-table"
import { createDataTableColumnHelper } from "@/shared/ui/data-table-config"
import { QueryError } from "@/shared/ui/query-error"
import { SearchInput } from "@/shared/ui/search-input"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/shared/ui/select"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import { TablePagination } from "@/shared/ui/table-pagination"
import { ProductStatusBadge } from "./product-status-badge"
import { describeAdminError } from "../model/errors"
import {
  ALL,
  buildProductQuery,
  type ProductStatusFilter,
} from "../model/filters"
import {
  useAdminShopCategories,
  useAdminShopProducts,
} from "../model/queries"
import type { AdminProduct } from "../types"

const DEFAULT_PAGE_SIZE = 10
const EMPTY_PRODUCTS: AdminProduct[] = []
const productColumnHelper = createDataTableColumnHelper<AdminProduct>()

export function ShopProductsSection({ shopID }: { shopID: number }) {
  const { t } = useTranslation("admin")
  const [search, setSearch] = useState("")
  const [statusFilter, setStatusFilter] = useState<ProductStatusFilter>(ALL)
  const [categoryFilter, setCategoryFilter] = useState(ALL)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)

  const debouncedSearch = useDebouncedValue(search, 300)
  const query = buildProductQuery({
    page,
    pageSize,
    search: debouncedSearch,
    status: statusFilter,
    categoryID: categoryFilter,
  })
  const productsQuery = useAdminShopProducts(shopID, query)
  const categoriesQuery = useAdminShopCategories(shopID)
  const products = productsQuery.data?.items ?? EMPTY_PRODUCTS
  const total = productsQuery.data?.total ?? 0
  const totalPages = productsQuery.data?.total_pages ?? 0
  const hasFilters =
    debouncedSearch.trim() !== "" ||
    statusFilter !== ALL ||
    categoryFilter !== ALL

  const statusItems = [
    { value: ALL, label: t("common.allStatuses") },
    { value: "on_shelf", label: t("productStatus.on_shelf") },
    { value: "off_shelf", label: t("productStatus.off_shelf") },
  ] satisfies { value: ProductStatusFilter; label: string }[]
  const categoryItems = [
    { value: ALL, label: t("products.filters.allCategories") },
    ...(categoriesQuery.data ?? []).map((category) => ({
      value: String(category.id),
      label: category.name,
    })),
  ]

  const columns = useMemo(
    () =>
      productColumnHelper.columns([
        productColumnHelper.accessor("name", {
          header: t("products.table.product"),
          cell: ({ row }) => (
            <div className="flex max-w-72 flex-col gap-0.5">
              <span className="truncate font-medium">
                {row.original.name}
              </span>
              {row.original.description ? (
                <span className="truncate text-xs text-muted-foreground">
                  {row.original.description}
                </span>
              ) : null}
            </div>
          ),
        }),
        productColumnHelper.accessor("category_name", {
          id: "category",
          header: t("products.table.category"),
          meta: { cellClassName: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() ?? t("common.uncategorized"),
        }),
        productColumnHelper.accessor("status", {
          header: t("products.table.status"),
          cell: ({ getValue }) => <ProductStatusBadge status={getValue()} />,
        }),
        productColumnHelper.accessor("sku_count", {
          header: t("products.table.skus"),
          meta: { cellClassName: "tabular-nums" },
        }),
        productColumnHelper.accessor("min_price_cents", {
          id: "price",
          header: t("products.table.price"),
          meta: { cellClassName: "tabular-nums" },
          cell: ({ row }) =>
            formatPriceRange(
              row.original.min_price_cents,
              row.original.max_price_cents,
            ) ?? "—",
        }),
        productColumnHelper.accessor("total_stock", {
          header: t("products.table.totalStock"),
          meta: { cellClassName: "tabular-nums" },
        }),
        productColumnHelper.accessor("available_stock", {
          header: t("products.table.availableStock"),
          meta: { cellClassName: "tabular-nums" },
          cell: ({ getValue }) => {
            const available = getValue()
            return (
              <span
                className={
                  available === 0
                    ? "font-medium text-destructive"
                    : undefined
                }
              >
                {available}
              </span>
            )
          },
        }),
        productColumnHelper.accessor("created_at", {
          header: t("products.table.createdAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
      ]),
    [t],
  )

  return (
    <Card className="gap-0 overflow-hidden p-0">
      <div className="flex flex-col gap-2 border-b p-4 lg:flex-row lg:items-center">
        <SearchInput
          containerClassName="lg:max-w-xs"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value)
            setPage(1)
          }}
          placeholder={t("products.searchPlaceholder")}
          aria-label={t("products.searchPlaceholder")}
        />
        <div className="flex flex-wrap items-center gap-2 lg:ml-auto">
          <Select
            items={statusItems}
            value={statusFilter}
            onValueChange={(value) => {
              if (value !== null) {
                setStatusFilter(value)
                setPage(1)
              }
            }}
          >
            <SelectTrigger
              className="w-36"
              aria-label={t("products.table.status")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {statusItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select
            items={categoryItems}
            value={categoryFilter}
            onValueChange={(value) => {
              if (value !== null) {
                setCategoryFilter(value)
                setPage(1)
              }
            }}
          >
            <SelectTrigger
              className="w-44"
              aria-label={t("products.table.category")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {categoryItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      </div>

      {productsQuery.error ? (
        <div className="px-4 pt-4">
          <QueryError
            title={t("common.loadError")}
            description={describeAdminError(productsQuery.error, t)}
            retryLabel={t("common.retry")}
            onRetry={productsQuery.refetch}
          />
        </div>
      ) : null}

      <DataTable
        columns={columns}
        data={products}
        getRowId={(row) => String(row.id)}
        isPending={productsQuery.isPending}
        skeleton={<ProductTableSkeleton />}
        emptyTitle={
          !hasFilters && total === 0 ? t("products.empty.title") : undefined
        }
        emptyDescription={
          !hasFilters && total === 0
            ? t("products.empty.description")
            : t("products.empty.filtered")
        }
      />

      <TablePagination
        page={page}
        pageSize={pageSize}
        total={total}
        totalPages={totalPages}
        onPageChange={setPage}
        onPageSizeChange={(value) => {
          setPageSize(value)
          setPage(1)
        }}
      />
    </Card>
  )
}

function ProductTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-3 w-56" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-20" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-16" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-8" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-24" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
