import { useMemo } from "react"
import { Pencil, Trash2 } from "lucide-react"
import { useTranslation } from "react-i18next"
import { formatDateTimeSeconds } from "@/shared/lib/format"
import { Button } from "@/shared/ui/button"
import {
  DataTable,
  createDataTableColumnHelper,
} from "@/shared/ui/data-table"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/shared/ui/tooltip"
import type { ProductCategory } from "../types"

const categoryColumnHelper = createDataTableColumnHelper<ProductCategory>()

export function CategoriesTable({
  categories,
  isPending,
  isCatalogEmpty,
  onEdit,
  onDelete,
}: {
  categories: ProductCategory[]
  isPending: boolean
  isCatalogEmpty: boolean
  onEdit: (category: ProductCategory) => void
  onDelete: (category: ProductCategory) => void
}) {
  const { t } = useTranslation("console")

  const columns = useMemo(
    () =>
      categoryColumnHelper.columns([
        categoryColumnHelper.accessor("name", {
          header: t("categories.table.name"),
          cell: ({ getValue }) => (
            <span className="font-medium">{getValue()}</span>
          ),
        }),
        categoryColumnHelper.accessor("product_count", {
          header: t("categories.table.productCount"),
          meta: { cellClassName: "tabular-nums" },
        }),
        categoryColumnHelper.accessor("created_at", {
          header: t("categories.table.createdAt"),
          meta: {
            cellClassName: "text-muted-foreground tabular-nums",
          },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
        categoryColumnHelper.accessor("updated_at", {
          header: t("categories.table.updatedAt"),
          meta: {
            cellClassName: "text-muted-foreground tabular-nums",
          },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
        categoryColumnHelper.display({
          id: "actions",
          header: t("categories.table.actions"),
          meta: {
            headerClassName: "text-right",
            cellClassName: "text-right",
          },
          cell: ({ row }) => (
            <div className="flex items-center justify-end gap-2">
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t("categories.actions.edit")}
                      onClick={() => onEdit(row.original)}
                    />
                  }
                >
                  <Pencil aria-hidden />
                </TooltipTrigger>
                <TooltipContent>
                  {t("categories.actions.edit")}
                </TooltipContent>
              </Tooltip>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t("categories.actions.delete")}
                      className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                      onClick={() => onDelete(row.original)}
                    />
                  }
                >
                  <Trash2 aria-hidden />
                </TooltipTrigger>
                <TooltipContent>
                  {t("categories.actions.delete")}
                </TooltipContent>
              </Tooltip>
            </div>
          ),
        }),
      ]),
    [onDelete, onEdit, t],
  )

  return (
    <DataTable
      columns={columns}
      data={categories}
      getRowId={(row) => String(row.id)}
      isPending={isPending}
      skeleton={<CategoryTableSkeleton />}
      emptyTitle={isCatalogEmpty ? t("categories.empty.title") : undefined}
      emptyDescription={
        isCatalogEmpty
          ? t("categories.empty.description")
          : t("categories.empty.filtered")
      }
    />
  )
}

function CategoryTableSkeleton() {
  return (
    <>
      {Array.from({ length: 4 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-10" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex justify-end gap-2">
              <Skeleton className="size-7" />
              <Skeleton className="size-7" />
            </div>
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
