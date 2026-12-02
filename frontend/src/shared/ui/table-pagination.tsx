import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/shared/ui/button"
import { SelectOptions } from "@/shared/ui/select"

const DEFAULT_PAGE_SIZE_OPTIONS = [10, 20, 50] as const

type TablePaginationProps = {
  page: number
  pageSize: number
  total: number
  totalPages: number
  onPageChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
  pageSizeOptions?: readonly number[]
}

export function TablePagination({
  page,
  pageSize,
  total,
  totalPages,
  onPageChange,
  onPageSizeChange,
  pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
}: TablePaginationProps) {
  const { t } = useTranslation("console")
  const visibleTotalPages = Math.max(1, totalPages)
  const visiblePage = Math.min(page, visibleTotalPages)
  const firstItem = total === 0 ? 0 : (visiblePage - 1) * pageSize + 1
  const lastItem = Math.min(visiblePage * pageSize, total)
  const pageSizeItems = pageSizeOptions.map((size) => ({
    value: String(size),
    label: String(size),
  }))

  return (
    <div className="flex flex-col gap-3 border-t px-4 py-3 text-sm text-muted-foreground sm:flex-row sm:items-center">
      <p aria-live="polite">
        {t("common.pagination.summary", {
          start: firstItem,
          end: lastItem,
          total,
        })}
      </p>
      <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
        <span>{t("common.pagination.rowsPerPage")}</span>
        <SelectOptions
          items={pageSizeItems}
          value={String(pageSize)}
          onChange={(value) => onPageSizeChange(Number(value))}
          label={t("common.pagination.rowsPerPage")}
          className="w-16"
          size="sm"
        />
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={t("common.pagination.previous")}
          disabled={visiblePage <= 1}
          onClick={() => onPageChange(visiblePage - 1)}
        >
          <ChevronLeftIcon aria-hidden />
        </Button>
        <span className="min-w-16 text-center tabular-nums">
          {t("common.pagination.pageOf", {
            page: visiblePage,
            totalPages: visibleTotalPages,
          })}
        </span>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={t("common.pagination.next")}
          disabled={totalPages === 0 || visiblePage >= totalPages}
          onClick={() => onPageChange(visiblePage + 1)}
        >
          <ChevronRightIcon aria-hidden />
        </Button>
      </div>
    </div>
  )
}
