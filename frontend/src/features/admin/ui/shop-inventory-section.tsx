import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import {
  formatDateTimeSeconds,
  formatPriceCents,
  formatSpecs,
} from "@/shared/lib/format"
import { useDebouncedValue } from "@/shared/hooks/use-debounced-value"
import { Badge } from "@/shared/ui/badge"
import { Card } from "@/shared/ui/card"
import { DataTable } from "@/shared/ui/data-table"
import { createDataTableColumnHelper } from "@/shared/ui/data-table-config"
import { QueryError } from "@/shared/ui/query-error"
import { SearchInput } from "@/shared/ui/search-input"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import { TablePagination } from "@/shared/ui/table-pagination"
import { ProductStatusBadge } from "./product-status-badge"
import { describeAdminError } from "../model/errors"
import { buildInventoryQuery } from "../model/filters"
import { useAdminShopInventory } from "../model/queries"
import type { AdminInventoryItem } from "../types"

const DEFAULT_PAGE_SIZE = 10
const EMPTY_INVENTORY: AdminInventoryItem[] = []
const inventoryColumnHelper =
  createDataTableColumnHelper<AdminInventoryItem>()

export function ShopInventorySection({ shopID }: { shopID: number }) {
  const { t } = useTranslation("admin")
  const [search, setSearch] = useState("")
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)

  const debouncedSearch = useDebouncedValue(search, 300)
  const query = buildInventoryQuery({
    page,
    pageSize,
    search: debouncedSearch,
  })
  const inventoryQuery = useAdminShopInventory(shopID, query)
  const items = inventoryQuery.data?.items ?? EMPTY_INVENTORY
  const total = inventoryQuery.data?.total ?? 0
  const totalPages = inventoryQuery.data?.total_pages ?? 0
  const hasFilters = debouncedSearch.trim() !== ""

  const columns = useMemo(
    () =>
      inventoryColumnHelper.columns([
        inventoryColumnHelper.accessor("product_name", {
          header: t("inventory.table.product"),
          cell: ({ row }) => (
            <div className="flex flex-col gap-1">
              <span className="font-medium">{row.original.product_name}</span>
              <ProductStatusBadge status={row.original.product_status} />
            </div>
          ),
        }),
        inventoryColumnHelper.display({
          id: "specs",
          header: t("inventory.table.specs"),
          meta: { cellClassName: "whitespace-normal" },
          cell: ({ row }) =>
            formatSpecs(row.original.specs, t("inventory.defaultSpecs")),
        }),
        inventoryColumnHelper.accessor("category_name", {
          id: "category",
          header: t("inventory.table.category"),
          meta: { cellClassName: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() ?? t("common.uncategorized"),
        }),
        inventoryColumnHelper.accessor("price_cents", {
          header: t("inventory.table.price"),
          meta: { cellClassName: "tabular-nums" },
          cell: ({ getValue }) => formatPriceCents(getValue()),
        }),
        inventoryColumnHelper.accessor("total_stock", {
          header: t("inventory.table.totalStock"),
          meta: { cellClassName: "tabular-nums" },
        }),
        inventoryColumnHelper.accessor("frozen_stock", {
          header: t("inventory.table.frozenStock"),
          meta: { cellClassName: "tabular-nums" },
        }),
        inventoryColumnHelper.accessor("available_stock", {
          header: t("inventory.table.availableStock"),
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
        inventoryColumnHelper.accessor("is_enabled", {
          header: t("inventory.table.status"),
          cell: ({ getValue }) => (
            <Badge variant={getValue() ? "secondary" : "outline"}>
              {getValue() ? t("inventory.enabled") : t("inventory.disabled")}
            </Badge>
          ),
        }),
        inventoryColumnHelper.accessor("updated_at", {
          header: t("inventory.table.updatedAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
      ]),
    [t],
  )

  return (
    <Card className="gap-0 overflow-hidden p-0">
      <div className="border-b p-4">
        <SearchInput
          containerClassName="sm:max-w-xs"
          value={search}
          onChange={(event) => {
            setSearch(event.target.value)
            setPage(1)
          }}
          placeholder={t("inventory.searchPlaceholder")}
          aria-label={t("inventory.searchPlaceholder")}
        />
      </div>

      {inventoryQuery.error ? (
        <div className="px-4 pt-4">
          <QueryError
            title={t("common.loadError")}
            description={describeAdminError(inventoryQuery.error, t)}
            retryLabel={t("common.retry")}
            onRetry={inventoryQuery.refetch}
          />
        </div>
      ) : null}

      <DataTable
        columns={columns}
        data={items}
        getRowId={(row) => String(row.sku_id)}
        isPending={inventoryQuery.isPending}
        skeleton={<InventoryTableSkeleton />}
        emptyTitle={
          !hasFilters && total === 0
            ? t("inventory.empty.title")
            : undefined
        }
        emptyDescription={
          !hasFilters && total === 0
            ? t("inventory.empty.description")
            : t("inventory.empty.filtered")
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

function InventoryTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-32" />
              <Skeleton className="h-5 w-16" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-40" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-20" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-20" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-16" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
