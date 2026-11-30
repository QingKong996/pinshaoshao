import type { OnChangeFn, SortingState } from "@tanstack/react-table"
import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import type { Product } from "../types"
import { useProductColumns } from "./product-table-columns"

export function ProductsTable({
  products,
  isPending,
  isCatalogEmpty,
  sorting,
  onSortingChange,
  productHref,
  onEdit,
  onToggleShelfStatus,
  onDelete,
}: {
  products: Product[]
  isPending: boolean
  isCatalogEmpty: boolean
  sorting: SortingState
  onSortingChange: OnChangeFn<SortingState>
  productHref: (productID: number) => string
  onEdit: (product: Product) => void
  onToggleShelfStatus: (product: Product) => void
  onDelete: (product: Product) => void
}) {
  const { t } = useTranslation("console")
  const columns = useProductColumns({
    productHref,
    onEdit,
    onToggleShelfStatus,
    onDelete,
  })

  return (
    <DataTable
      columns={columns}
      data={products}
      getRowId={(row) => String(row.id)}
      isPending={isPending}
      skeleton={<ProductTableSkeleton />}
      emptyTitle={isCatalogEmpty ? t("products.empty.title") : undefined}
      emptyDescription={
        isCatalogEmpty
          ? t("products.empty.description")
          : t("products.empty.filtered")
      }
      sorting={sorting}
      onSortingChange={onSortingChange}
      getSortLabel={(column) => t("products.table.sortBy", { column })}
    />
  )
}

function ProductTableSkeleton() {
  return (
    <>
      {Array.from({ length: 5 }, (_, index) => (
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
            <Skeleton className="h-4 w-8" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-24" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex justify-end gap-2">
              <Skeleton className="size-7" />
              <Skeleton className="size-7" />
              <Skeleton className="size-7" />
            </div>
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
