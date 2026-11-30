import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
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
      skeleton={<ShipmentsTableSkeleton />}
      emptyTitle={isEmpty ? t("merchant.empty.title") : undefined}
      emptyDescription={
        isEmpty
          ? t("merchant.empty.description")
          : t("merchant.empty.filtered")
      }
    />
  )
}

function ShipmentsTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-3 w-20" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-3 w-28" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-3 w-32" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-24" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-36" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-7 w-20" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
