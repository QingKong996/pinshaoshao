import { useTranslation } from "react-i18next"
import { SearchInput } from "@/shared/ui/search-input"
import { SelectOptions } from "@/shared/ui/select"
import { ALL, UNCATEGORIZED, type StatusFilter } from "../model/filters"
import type { ProductCategory } from "../types"

export function ProductsFilters({
  search,
  onSearchChange,
  statusFilter,
  onStatusFilterChange,
  categoryFilter,
  onCategoryFilterChange,
  categories,
}: {
  search: string
  onSearchChange: (search: string) => void
  statusFilter: StatusFilter
  onStatusFilterChange: (status: StatusFilter) => void
  categoryFilter: string
  onCategoryFilterChange: (category: string) => void
  categories: ProductCategory[]
}) {
  const { t } = useTranslation("console")
  const statusItems = [
    { value: ALL, label: t("products.filters.allStatuses") },
    { value: "on_shelf", label: t("productStatus.on_shelf") },
    { value: "off_shelf", label: t("productStatus.off_shelf") },
  ] satisfies { value: StatusFilter; label: string }[]
  const categoryItems = [
    { value: ALL, label: t("products.filters.allCategories") },
    { value: UNCATEGORIZED, label: t("products.filters.uncategorized") },
    ...categories.map((category) => ({
      value: String(category.id),
      label: category.name,
    })),
  ]

  return (
    <div className="flex flex-col gap-2 border-b p-4 lg:flex-row lg:items-center">
      <SearchInput
        containerClassName="lg:max-w-xs"
        value={search}
        onChange={(event) => onSearchChange(event.target.value)}
        placeholder={t("products.searchPlaceholder")}
        aria-label={t("products.searchPlaceholder")}
      />
      <div className="flex flex-wrap items-center gap-2 lg:ml-auto">
        <SelectOptions
          items={statusItems}
          value={statusFilter}
          onChange={onStatusFilterChange}
          label={t("products.table.status")}
          className="w-36"
        />
        <SelectOptions
          items={categoryItems}
          value={categoryFilter}
          onChange={onCategoryFilterChange}
          label={t("products.table.category")}
          className="w-44"
        />
      </div>
    </div>
  )
}
