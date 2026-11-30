import type { ReactNode } from "react"
import {
  createColumnHelper,
  rowSortingFeature,
  tableFeatures,
  useTable,
  type ColumnDef,
  type OnChangeFn,
  type RowData,
  type SortingState,
} from "@tanstack/react-table"
import { cn } from "cn"
import { ArrowDown, ArrowUp, ChevronsUpDown } from "lucide-react"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/shared/ui/table"
import { TableEmptyState } from "@/shared/ui/table-empty-state"

export type DataTableColumnMeta = {
  cellClassName?: string
  headerClassName?: string
}

export const dataTableFeatures = tableFeatures({
  rowSortingFeature,
  columnMeta: {} as DataTableColumnMeta,
})

export function createDataTableColumnHelper<TData extends RowData>() {
  return createColumnHelper<typeof dataTableFeatures, TData>()
}

export type DataTableColumnDef<TData extends RowData> = ColumnDef<
  typeof dataTableFeatures,
  TData,
  never
>

type DataTableProps<TData extends RowData> = {
  // TanStack Table v9 column defs are invariant on TValue, so accept any accessor value type.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  columns: ColumnDef<typeof dataTableFeatures, TData, any>[]
  data: TData[]
  getRowId: (row: TData) => string
  isPending: boolean
  skeleton: ReactNode
  emptyTitle?: string
  emptyDescription: string
  sorting?: SortingState
  onSortingChange?: OnChangeFn<SortingState>
  getSortLabel?: (columnLabel: string) => string
}

export function DataTable<TData extends RowData>({
  columns,
  data,
  getRowId,
  isPending,
  skeleton,
  emptyTitle,
  emptyDescription,
  sorting,
  onSortingChange,
  getSortLabel,
}: DataTableProps<TData>) {
  const sortable = Boolean(onSortingChange)
  const table = useTable({
    features: dataTableFeatures,
    columns,
    data,
    getRowId,
    enableSorting: sortable,
    ...(sortable
      ? {
          state: { sorting },
          onSortingChange,
          manualSorting: true,
          enableMultiSort: false,
          enableSortingRemoval: false,
        }
      : {}),
  })

  const rows = table.getRowModel().rows
  const columnCount = table.getAllLeafColumns().length

  return (
    <Table>
      <TableHeader>
        {table.getHeaderGroups().map((headerGroup) => (
          <TableRow key={headerGroup.id}>
            {headerGroup.headers.map((header) => {
              const meta = header.column.columnDef.meta
              const canSort = sortable && header.column.getCanSort()
              const sortDirection = canSort
                ? header.column.getIsSorted()
                : false
              const headerLabel =
                typeof header.column.columnDef.header === "string"
                  ? header.column.columnDef.header
                  : undefined
              const ariaSort =
                sortDirection === "asc"
                  ? "ascending"
                  : sortDirection === "desc"
                    ? "descending"
                    : "none"

              return (
                <TableHead
                  key={header.id}
                  aria-sort={canSort ? ariaSort : undefined}
                  className={cn("px-4", meta?.headerClassName)}
                >
                  {header.isPlaceholder ? null : canSort ? (
                    <button
                      type="button"
                      className="inline-flex items-center gap-1 rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
                      aria-label={
                        headerLabel && getSortLabel
                          ? getSortLabel(headerLabel)
                          : undefined
                      }
                      onClick={header.column.getToggleSortingHandler()}
                    >
                      <table.FlexRender header={header} />
                      {sortDirection === "asc" ? (
                        <ArrowUp className="size-3.5" aria-hidden />
                      ) : sortDirection === "desc" ? (
                        <ArrowDown className="size-3.5" aria-hidden />
                      ) : (
                        <ChevronsUpDown
                          className="size-3.5 text-muted-foreground/60"
                          aria-hidden
                        />
                      )}
                    </button>
                  ) : (
                    <table.FlexRender header={header} />
                  )}
                </TableHead>
              )
            })}
          </TableRow>
        ))}
      </TableHeader>
      <TableBody>
        {isPending ? (
          skeleton
        ) : rows.length === 0 ? (
          <TableEmptyState
            colSpan={columnCount}
            title={emptyTitle}
            description={emptyDescription}
          />
        ) : (
          rows.map((row) => (
            <TableRow key={row.id}>
              {row.getAllCells().map((cell) => (
                <TableCell
                  key={cell.id}
                  className={cn(
                    "px-4 py-3",
                    cell.column.columnDef.meta?.cellClassName,
                  )}
                >
                  <table.FlexRender cell={cell} />
                </TableCell>
              ))}
            </TableRow>
          ))
        )}
      </TableBody>
    </Table>
  )
}
