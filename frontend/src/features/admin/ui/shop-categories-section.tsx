import { useDeferredValue, useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { formatDateTimeSeconds } from "@/shared/lib/format"
import { Card } from "@/shared/ui/card"
import { DataTable } from "@/shared/ui/data-table"
import { createDataTableColumnHelper } from "@/shared/ui/data-table-config"
import { QueryError } from "@/shared/ui/query-error"
import { SearchInput } from "@/shared/ui/search-input"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import { describeAdminError } from "../model/errors"
import { useAdminShopCategories } from "../model/queries"
import type { AdminCategory } from "../types"

const EMPTY_CATEGORIES: AdminCategory[] = []
const categoryColumnHelper = createDataTableColumnHelper<AdminCategory>()

export function ShopCategoriesSection({ shopID }: { shopID: number }) {
  const { t } = useTranslation("admin")
  const [search, setSearch] = useState("")
  const deferredSearch = useDeferredValue(search)
  const categoriesQuery = useAdminShopCategories(shopID)
  const categories = categoriesQuery.data ?? EMPTY_CATEGORIES
  const normalizedSearch = deferredSearch.trim().toLocaleLowerCase()
  const filteredCategories = useMemo(
    () =>
      normalizedSearch
        ? categories.filter((category) =>
            category.name.toLocaleLowerCase().includes(normalizedSearch),
          )
        : categories,
    [categories, normalizedSearch],
  )

  const columns = useMemo(
    () =>
      categoryColumnHelper.columns([
        categoryColumnHelper.accessor("name", {
          header: t("categories.table.name"),
          cell: ({ getValue }) => (
            <span className="font-medium">{getValue()}</span>
          ),
        }),
        categoryColumnHelper.accessor("product_count", {
          header: t("categories.table.productCount"),
          meta: { cellClassName: "tabular-nums" },
        }),
        categoryColumnHelper.accessor("created_at", {
          header: t("categories.table.createdAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
        categoryColumnHelper.accessor("updated_at", {
          header: t("categories.table.updatedAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
      ]),
    [t],
  )

  return (
    <Card className="gap-0 overflow-hidden p-0">
      <div className="flex flex-col gap-2 border-b p-4 sm:flex-row sm:items-center">
        <SearchInput
          containerClassName="sm:max-w-xs"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder={t("categories.searchPlaceholder")}
          aria-label={t("categories.searchPlaceholder")}
        />
        <p className="text-sm text-muted-foreground sm:ml-auto">
          {t("categories.count", { count: filteredCategories.length })}
        </p>
      </div>

      {categoriesQuery.error ? (
        <div className="px-4 pt-4">
          <QueryError
            title={t("common.loadError")}
            description={describeAdminError(categoriesQuery.error, t)}
            retryLabel={t("common.retry")}
            onRetry={categoriesQuery.refetch}
          />
        </div>
      ) : null}

      <DataTable
        columns={columns}
        data={filteredCategories}
        getRowId={(row) => String(row.id)}
        isPending={categoriesQuery.isPending}
        skeleton={<CategoryTableSkeleton />}
        emptyTitle={
          normalizedSearch === "" && categories.length === 0
            ? t("categories.empty.title")
            : undefined
        }
        emptyDescription={
          normalizedSearch === "" && categories.length === 0
            ? t("categories.empty.description")
            : t("categories.empty.filtered")
        }
      />
    </Card>
  )
}

function CategoryTableSkeleton() {
  return (
    <>
      {Array.from({ length: 4 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
