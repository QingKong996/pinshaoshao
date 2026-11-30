import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import type { MerchantOrder } from "../types"
import { useMerchantOrderColumns } from "./orders-table-columns"

export function OrdersTable({
  orders,
  isPending,
  isEmpty,
  renderRowActions,
}: {
  orders: MerchantOrder[]
  isPending: boolean
  isEmpty: boolean
  renderRowActions?: (order: MerchantOrder) => ReactNode
}) {
  const { t } = useTranslation("console")
  const columns = useMerchantOrderColumns(renderRowActions)

  return (
    <DataTable
      columns={columns}
      data={orders}
      getRowId={(row) => String(row.id)}
      isPending={isPending}
      skeleton={<OrdersTableSkeleton />}
      emptyTitle={isEmpty ? t("orders.empty.title") : undefined}
      emptyDescription={
        isEmpty ? t("orders.empty.description") : t("orders.empty.filtered")
      }
    />
  )
}

function OrdersTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-16" />
              <Skeleton className="h-3 w-24" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-24" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-8" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-20" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
