import { useState } from "react"
import { useTranslation } from "react-i18next"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { PaginatedTableCard } from "@/shared/ui/paginated-table-card"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { useTablePagination } from "@/shared/hooks/use-table-pagination"
import { describeShipmentError } from "../model/errors"
import {
  ALL,
  buildShipmentListQuery,
  type ShipmentStatusFilter,
} from "../model/filters"
import { useMerchantShipments } from "../model/queries"
import type { ShipmentSummary } from "../types"
import { ShipmentDispatchButton } from "./shipment-dispatch-button"
import { ShipmentsFilters } from "./shipments-filters"
import { ShipmentsTable } from "./shipments-table"

const EMPTY_SHIPMENTS: ShipmentSummary[] = []

export default function MerchantShipmentsPage() {
  const { t } = useTranslation("logistics")
  useDocumentTitle(t("documentTitle.list"))

  const [statusFilter, setStatusFilter] =
    useState<ShipmentStatusFilter>(ALL)
  const pagination = useTablePagination()
  const { page, pageSize, onPageChange: setPage } = pagination

  const shipmentsQuery = useMerchantShipments(
    buildShipmentListQuery({ page, pageSize, statusFilter }),
  )
  const shipments = shipmentsQuery.data?.items ?? EMPTY_SHIPMENTS
  const total = shipmentsQuery.data?.total ?? 0
  const totalPages = shipmentsQuery.data?.total_pages ?? 0
  const lastPage = Math.max(1, totalPages)
  if (shipmentsQuery.data?.page === page && page > lastPage) {
    setPage(lastPage)
  }
  const hasFilters = statusFilter !== ALL

  function changeStatusFilter(nextStatus: ShipmentStatusFilter) {
    setStatusFilter(nextStatus)
    setPage(1)
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("merchant.title")}
        description={t("merchant.description")}
        actions={<ShipmentDispatchButton />}
      />

      <PaginatedTableCard
        filters={
          <ShipmentsFilters
            statusFilter={statusFilter}
            onStatusFilterChange={changeStatusFilter}
          />
        }
        error={shipmentsQuery.error && (
          <QueryError
            title={t("errors.loadTitle")}
            description={describeShipmentError(shipmentsQuery.error, t)}
            retryLabel={t("actions.retry")}
            onRetry={shipmentsQuery.refetch}
          />
        )}
        showErrorOutside={!shipmentsQuery.data}
        pagination={{ ...pagination, total, totalPages }}
      >
        <ShipmentsTable
          shipments={shipments}
          isPending={shipmentsQuery.isPending}
          isEmpty={!hasFilters && total === 0}
        />
      </PaginatedTableCard>
    </div>
  )
}
