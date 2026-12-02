import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { DataTable } from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableSkeleton } from "@/shared/ui/table-skeleton"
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
      skeleton={
        <TableSkeleton
          cells={[
            <div key="order" className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-16" />
              <Skeleton className="h-3 w-24" />
            </div>,
            "h-5 w-24",
            "h-4 w-8",
            "h-4 w-20",
            "h-4 w-32",
          ]}
        />
      }
      emptyTitle={isEmpty ? t("orders.empty.title") : undefined}
      emptyDescription={
        isEmpty ? t("orders.empty.description") : t("orders.empty.filtered")
      }
    />
  )
}
