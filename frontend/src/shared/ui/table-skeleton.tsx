import type { ReactNode } from "react"
import { Skeleton } from "./skeleton"
import { TableCell, TableRow } from "./table"

export function TableSkeleton({
  cells,
  rows = 6,
  cellClassName = "px-4 py-3",
}: {
  cells: ReactNode[]
  rows?: number
  cellClassName?: string
}) {
  return Array.from({ length: rows }, (_, row) => (
    <TableRow key={row}>
      {cells.map((cell, column) => (
        <TableCell key={column} className={cellClassName}>
          {typeof cell === "string" ? <Skeleton className={cell} /> : cell}
        </TableCell>
      ))}
    </TableRow>
  ))
}
