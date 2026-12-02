import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableSkeleton } from "@/shared/ui/table-skeleton"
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
      skeleton={
        <TableSkeleton
          cells={[
            "h-4 w-32",
            "h-4 w-40",
            "h-4 w-20",
            "h-4 w-20",
            "h-4 w-10",
            "h-4 w-10",
            "h-4 w-10",
            "h-5 w-16",
            "h-4 w-32",
            <div key="actions" className="flex justify-end">
              <Skeleton className="size-7" />
            </div>,
          ]}
        />
      }
      emptyTitle={isEmpty ? t("inventory.empty.title") : undefined}
      emptyDescription={
        isEmpty ? t("inventory.empty.description") : t("inventory.empty.filtered")
      }
    />
  )
}
