import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableSkeleton } from "@/shared/ui/table-skeleton"
import type { ShipmentSummary } from "../types"
import { useShipmentColumns } from "./shipments-table-columns"

export function ShipmentsTable({
  shipments,
  isPending,
  isEmpty,
}: {
  shipments: ShipmentSummary[]
  isPending: boolean
  isEmpty: boolean
}) {
  const { t } = useTranslation("logistics")
  const columns = useShipmentColumns()

  return (
    <DataTable
      columns={columns}
      data={shipments}
      getRowId={(row) => row.shipment_no}
      isPending={isPending}
      skeleton={
        <TableSkeleton
          cells={[
            <div key="shipment" className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-3 w-20" />
            </div>,
            <div key="order" className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-3 w-28" />
            </div>,
            <div key="receiver" className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-3 w-32" />
            </div>,
            "h-5 w-24",
            "h-4 w-32",
            "h-4 w-36",
            "h-7 w-20",
          ]}
        />
      }
      emptyTitle={isEmpty ? t("merchant.empty.title") : undefined}
      emptyDescription={
        isEmpty
          ? t("merchant.empty.description")
          : t("merchant.empty.filtered")
      }
    />
  )
}
