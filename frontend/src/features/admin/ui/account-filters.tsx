import { useTranslation } from "react-i18next"
import { SearchInput } from "@/shared/ui/search-input"
import { SelectOptions } from "@/shared/ui/select"
import { ALL, type AccountStatusFilter } from "../model/filters"

export function AccountFilters({
  search,
  onSearchChange,
  status,
  onStatusChange,
  searchPlaceholder,
}: {
  search: string
  onSearchChange: (value: string) => void
  status: AccountStatusFilter
  onStatusChange: (value: AccountStatusFilter) => void
  searchPlaceholder: string
}) {
  const { t } = useTranslation("admin")
  const statusItems = [
    { value: ALL, label: t("common.allStatuses") },
    { value: "active", label: t("status.active") },
    { value: "banned", label: t("status.banned") },
  ] satisfies { value: AccountStatusFilter; label: string }[]

  return (
    <div className="flex flex-col gap-2 border-b p-4 sm:flex-row sm:items-center">
      <SearchInput
        containerClassName="sm:max-w-sm"
        value={search}
        onChange={(event) => onSearchChange(event.target.value)}
        placeholder={searchPlaceholder}
        aria-label={searchPlaceholder}
      />
      <SelectOptions
        items={statusItems}
        value={status}
        onChange={onStatusChange}
        label={t("common.allStatuses")}
        className="w-36 sm:ml-auto"
      />
    </div>
  )
}
