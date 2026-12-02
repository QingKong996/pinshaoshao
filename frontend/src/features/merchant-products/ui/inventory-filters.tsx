import { useTranslation } from "react-i18next"
import { SearchInput } from "@/shared/ui/search-input"
import { SelectOptions } from "@/shared/ui/select"
import { ALL, type StockFilter } from "../model/inventory"

type CategoryFilterItem = {
  value: string
  label: string
}

export function InventoryFilters({
  search,
  onSearchChange,
  categoryItems,
  categoryFilter,
  onCategoryFilterChange,
  stockFilter,
  onStockFilterChange,
}: {
  search: string
  onSearchChange: (search: string) => void
  categoryItems: CategoryFilterItem[]
  categoryFilter: string
  onCategoryFilterChange: (category: string) => void
  stockFilter: StockFilter
  onStockFilterChange: (stock: StockFilter) => void
}) {
  const { t } = useTranslation("console")
  const stockItems = [
    { value: ALL, label: t("inventory.filters.allStock") },
    { value: "in_stock", label: t("inventory.filters.inStock") },
    { value: "out_of_stock", label: t("inventory.filters.outOfStock") },
  ] satisfies { value: StockFilter; label: string }[]
  const categoryOptions = [
    { value: ALL, label: t("inventory.filters.allCategories") },
    ...categoryItems,
  ]

  return (
    <div className="flex flex-col gap-2 border-b p-4 lg:flex-row lg:items-center">
      <SearchInput
        containerClassName="lg:max-w-xs"
        value={search}
        onChange={(event) => onSearchChange(event.target.value)}
        placeholder={t("inventory.searchPlaceholder")}
        aria-label={t("inventory.searchPlaceholder")}
      />
      <div className="flex flex-wrap items-center gap-2 lg:ml-auto">
        <SelectOptions
          items={categoryOptions}
          value={categoryFilter}
          onChange={onCategoryFilterChange}
          label={t("inventory.table.category")}
          className="w-44"
        />
        <SelectOptions
          items={stockItems}
          value={stockFilter}
          onChange={onStockFilterChange}
          label={t("inventory.table.availableStock")}
          className="w-36"
        />
      </div>
    </div>
  )
}
