import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import type { InventoryItem } from "../types"
import { useInventoryColumns } from "./inventory-table-columns"

export function InventoryTable({
  items,
  isPending,
  isEmpty,
  productHref,
  onAdjustStock,
}: {
  items: InventoryItem[]
  isPending: boolean
  isEmpty: boolean
  productHref: (productID: number) => string
  onAdjustStock: (item: InventoryItem) => void
}) {
  const { t } = useTranslation("console")
  const columns = useInventoryColumns({ productHref, onAdjustStock })

  return (
    <DataTable
      columns={columns}
      data={items}
      getRowId={(row) => String(row.sku_id)}
      isPending={isPending}
      skeleton={<InventoryTableSkeleton />}
      emptyTitle={isEmpty ? t("inventory.empty.title") : undefined}
      emptyDescription={
        isEmpty ? t("inventory.empty.description") : t("inventory.empty.filtered")
      }
    />
  )
}

function InventoryTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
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
          <TableCell className="px-4 py-3">
            <div className="flex justify-end">
              <Skeleton className="size-7" />
            </div>
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
