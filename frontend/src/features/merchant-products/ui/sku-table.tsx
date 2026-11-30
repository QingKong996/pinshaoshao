import { useMemo } from "react"
import {
  createColumnHelper,
  tableFeatures,
  useTable,
} from "@tanstack/react-table"
import { Pencil, Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import { Button } from "@/shared/ui/button"
import { Skeleton } from "@/shared/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/shared/ui/table"
import { formatPriceCents, formatSpecs } from "@/shared/lib/format"
import { TableEmptyState } from "@/shared/ui/table-empty-state"
import type { ProductSKU } from "../types"

const skuFeatures = tableFeatures({
  columnMeta: {} as {
    cellClassName?: string
    headerClassName?: string
  },
})
const skuColumnHelper = createColumnHelper<typeof skuFeatures, ProductSKU>()

export function SKUTable({
  skus,
  isPending,
  showEmpty,
  onEdit,
  onDelete,
}: {
  skus: ProductSKU[]
  isPending: boolean
  showEmpty: boolean
  onEdit: (sku: ProductSKU) => void
  onDelete: (sku: ProductSKU) => void
}) {
  const { t } = useTranslation("console")

  const columns = useMemo(
    () =>
      skuColumnHelper.columns([
        skuColumnHelper.accessor("id", {
          id: "specs",
          header: t("productDetail.skus.table.specs"),
          cell: ({ row }) => (
            <span className="whitespace-normal">
              {formatSpecs(
                row.original.specs,
                t("productDetail.skus.defaultSpecs"),
              )}
            </span>
          ),
        }),
        skuColumnHelper.accessor("price_cents", {
          header: t("productDetail.skus.table.price"),
          cell: ({ getValue }) => (
            <span className="tabular-nums">{formatPriceCents(getValue())}</span>
          ),
        }),
        skuColumnHelper.accessor("is_enabled", {
          header: t("productDetail.skus.table.enabled"),
          cell: ({ getValue }) => (
            <Badge variant={getValue() ? "secondary" : "outline"}>
              {getValue()
                ? t("productDetail.skus.enabled")
                : t("productDetail.skus.disabled")}
            </Badge>
          ),
        }),
        skuColumnHelper.display({
          id: "actions",
          header: t("productDetail.skus.table.actions"),
          cell: ({ row }) => (
            <div className="flex justify-end gap-1">
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("productDetail.skus.actions.edit")}
                onClick={() => onEdit(row.original)}
              >
                <Pencil aria-hidden />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("productDetail.skus.actions.delete")}
                onClick={() => onDelete(row.original)}
              >
                <Trash2 aria-hidden />
              </Button>
            </div>
          ),
        }),
      ]),
    [onDelete, onEdit, t],
  )

  const table = useTable({
    features: skuFeatures,
    columns,
    data: skus,
    getRowId: (row) => String(row.id),
  })
  const rows = table.getRowModel().rows
  const columnCount = table.getAllLeafColumns().length

  return (
    <Table>
      <TableHeader>
        {table.getHeaderGroups().map((headerGroup) => (
          <TableRow key={headerGroup.id}>
            {headerGroup.headers.map((header) => (
              <TableHead key={header.id}>
                {header.isPlaceholder ? null : (
                  <div
                    className={
                      header.column.id === "actions" ? "text-right" : undefined
                    }
                  >
                    <table.FlexRender header={header} />
                  </div>
                )}
              </TableHead>
            ))}
          </TableRow>
        ))}
      </TableHeader>
      <TableBody>
        {isPending ? <SKUTableSkeleton /> : null}

        {showEmpty && rows.length === 0 ? (
          <TableEmptyState
            colSpan={columnCount}
            title={t("productDetail.skus.empty.title")}
            description={t("productDetail.skus.empty.description")}
            compact
          />
        ) : null}

        {rows.map((row) => (
          <TableRow key={row.id}>
            {row.getAllCells().map((cell) => (
              <TableCell key={cell.id}>
                <table.FlexRender cell={cell} />
              </TableCell>
            ))}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function SKUTableSkeleton() {
  return (
    <>
      {Array.from({ length: 3 }, (_, index) => (
        <TableRow key={index}>
          <TableCell>
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-4 w-16" />
          </TableCell>
          <TableCell>
            <Skeleton className="h-5 w-16" />
          </TableCell>
          <TableCell>
            <Skeleton className="ml-auto h-6 w-16" />
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
