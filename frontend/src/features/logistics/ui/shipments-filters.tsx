import { useTranslation } from "react-i18next"
import { SelectOptions } from "@/shared/ui/select"
import {
  ALL,
  SHIPMENT_STATUSES,
  type ShipmentStatusFilter,
} from "../model/filters"

export function ShipmentsFilters({
  statusFilter,
  onStatusFilterChange,
}: {
  statusFilter: ShipmentStatusFilter
  onStatusFilterChange: (status: ShipmentStatusFilter) => void
}) {
  const { t } = useTranslation("logistics")
  const statusItems = [
    { value: ALL, label: t("merchant.filters.allStatuses") },
    ...SHIPMENT_STATUSES.map((status) => ({
      value: status,
      label: t(`status.${status}`),
    })),
  ] satisfies { value: ShipmentStatusFilter; label: string }[]

  return (
    <div className="flex flex-col gap-2 border-b p-4 sm:flex-row sm:items-center">
      <p className="text-sm text-muted-foreground">
        {t("merchant.filters.description")}
      </p>
      <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
        <SelectOptions
          items={statusItems}
          value={statusFilter}
          onChange={onStatusFilterChange}
          label={t("merchant.table.status")}
          className="w-44"
        />
      </div>
    </div>
  )
}
