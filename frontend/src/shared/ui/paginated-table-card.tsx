import type { ComponentProps, ReactNode } from "react"
import { Card } from "./card"
import { TablePagination } from "./table-pagination"

export function PaginatedTableCard({
  children,
  filters,
  error,
  showErrorOutside,
  pagination,
}: {
  children: ReactNode
  filters: ReactNode
  error: ReactNode
  showErrorOutside?: boolean
  pagination: ComponentProps<typeof TablePagination>
}) {
  if (error && showErrorOutside) {
    return error
  }

  return (
    <Card className="gap-0 overflow-hidden p-0">
      {filters}
      {error && <div className="px-4 pt-4">{error}</div>}
      {children}
      <TablePagination {...pagination} />
    </Card>
  )
}
