import { useMemo, useState } from "react"
import { AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { formatDateTimeSeconds } from "@/shared/lib/format"
import { useDebouncedValue } from "@/shared/hooks/use-debounced-value"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"
import { Card } from "@/shared/ui/card"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { DataTable } from "@/shared/ui/data-table"
import { createDataTableColumnHelper } from "@/shared/ui/data-table-config"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableCell, TableRow } from "@/shared/ui/table"
import { TablePagination } from "@/shared/ui/table-pagination"
import { AccountFilters } from "./account-filters"
import { AccountStatusBadge } from "./account-status-badge"
import { describeAdminError } from "../model/errors"
import {
  ALL,
  buildPageQuery,
  type AccountStatusFilter,
} from "../model/filters"
import { useUpdateShopStatus } from "../model/mutations"
import { useAdminShops } from "../model/queries"
import type { AdminShop } from "../types"

const DEFAULT_PAGE_SIZE = 10
const EMPTY_SHOPS: AdminShop[] = []
const shopColumnHelper = createDataTableColumnHelper<AdminShop>()

export default function AdminShopsPage() {
  const { t } = useTranslation("admin")
  useDocumentTitle(t("documentTitle.shops"))

  const [search, setSearch] = useState("")
  const [statusFilter, setStatusFilter] = useState<AccountStatusFilter>(ALL)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [statusTarget, setStatusTarget] = useState<AdminShop | null>(null)

  const debouncedSearch = useDebouncedValue(search, 300)
  const query = buildPageQuery({
    page,
    pageSize,
    search: debouncedSearch,
    status: statusFilter,
  })
  const shopsQuery = useAdminShops(query)
  const updateStatus = useUpdateShopStatus()
  const shops = shopsQuery.data?.items ?? EMPTY_SHOPS
  const total = shopsQuery.data?.total ?? 0
  const totalPages = shopsQuery.data?.total_pages ?? 0
  const hasFilters = debouncedSearch.trim() !== "" || statusFilter !== ALL

  const columns = useMemo(
    () =>
      shopColumnHelper.columns([
        shopColumnHelper.accessor("name", {
          header: t("shops.table.shop"),
          cell: ({ row }) => (
            <div className="flex max-w-72 flex-col gap-0.5">
              <Link
                to={`/admin/shops/${row.original.id}`}
                className="truncate font-medium hover:underline"
              >
                {row.original.name || row.original.username}
              </Link>
              <span className="truncate text-xs text-muted-foreground">
                {row.original.username}
              </span>
            </div>
          ),
        }),
        shopColumnHelper.accessor("email", {
          header: t("shops.table.email"),
          meta: { cellClassName: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() || "—",
        }),
        shopColumnHelper.accessor("status", {
          header: t("shops.table.status"),
          cell: ({ getValue }) => <AccountStatusBadge status={getValue()} />,
        }),
        shopColumnHelper.display({
          id: "products",
          header: t("shops.table.products"),
          meta: { cellClassName: "tabular-nums" },
          cell: ({ row }) => (
            <div className="flex flex-col gap-0.5">
              <span>{row.original.product_count}</span>
              <span className="text-xs text-muted-foreground">
                {t("shops.table.onShelfProducts", {
                  count: row.original.on_shelf_product_count,
                })}
              </span>
            </div>
          ),
        }),
        shopColumnHelper.accessor("sku_count", {
          header: t("shops.table.skus"),
          meta: { cellClassName: "tabular-nums" },
        }),
        shopColumnHelper.accessor("created_at", {
          header: t("shops.table.createdAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
        shopColumnHelper.display({
          id: "actions",
          header: t("shops.table.actions"),
          meta: {
            headerClassName: "text-right",
            cellClassName: "text-right",
          },
          cell: ({ row }) => {
            const shop = row.original
            const willBan = shop.status === "active"
            return (
              <div className="flex items-center justify-end gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  nativeButton={false}
                  render={<Link to={`/admin/shops/${shop.id}`} />}
                >
                  {t("shops.actions.view")}
                </Button>
                <Button
                  variant={willBan ? "destructive-ghost" : "outline"}
                  size="sm"
                  onClick={() => {
                    updateStatus.reset()
                    setStatusTarget(shop)
                  }}
                >
                  {willBan ? t("shops.actions.ban") : t("shops.actions.unban")}
                </Button>
              </div>
            )
          },
        }),
      ]),
    [t, updateStatus],
  )

  function changeSearch(value: string) {
    setSearch(value)
    setPage(1)
  }

  function changeStatusFilter(value: AccountStatusFilter) {
    setStatusFilter(value)
    setPage(1)
  }

  function changePageSize(value: number) {
    setPageSize(value)
    setPage(1)
  }

  function confirmStatusChange() {
    if (!statusTarget) {
      return
    }
    const nextStatus = statusTarget.status === "active" ? "banned" : "active"
    updateStatus.mutate(
      { shopID: statusTarget.id, status: nextStatus },
      {
        onSuccess: () => {
          if (statusFilter !== ALL && shops.length === 1 && page > 1) {
            setPage(page - 1)
          }
        },
        onSettled: () => setStatusTarget(null),
      },
    )
  }

  const willBan = statusTarget?.status === "active"
  const dialogMode = willBan ? "ban" : "activate"

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t("shops.title")} />

      {shopsQuery.error && !shopsQuery.data ? (
        <QueryError
          title={t("common.loadError")}
          description={describeAdminError(shopsQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={shopsQuery.refetch}
        />
      ) : (
        <Card className="gap-0 overflow-hidden p-0">
          <AccountFilters
            search={search}
            onSearchChange={changeSearch}
            status={statusFilter}
            onStatusChange={changeStatusFilter}
            searchPlaceholder={t("shops.searchPlaceholder")}
          />

          {shopsQuery.error ? (
            <div className="px-4 pt-4">
              <QueryError
                title={t("common.loadError")}
                description={describeAdminError(shopsQuery.error, t)}
                retryLabel={t("common.retry")}
                onRetry={shopsQuery.refetch}
              />
            </div>
          ) : null}

          {updateStatus.error ? (
            <div className="px-4 pt-4">
              <Alert variant="destructive">
                <AlertCircle aria-hidden />
                <AlertTitle>{t("common.actionError")}</AlertTitle>
                <AlertDescription>
                  {describeAdminError(updateStatus.error, t)}
                </AlertDescription>
              </Alert>
            </div>
          ) : null}

          <DataTable
            columns={columns}
            data={shops}
            getRowId={(row) => String(row.id)}
            isPending={shopsQuery.isPending}
            skeleton={<ShopTableSkeleton />}
            emptyTitle={
              !hasFilters && total === 0 ? t("shops.empty.title") : undefined
            }
            emptyDescription={
              !hasFilters && total === 0
                ? t("shops.empty.description")
                : t("shops.empty.filtered")
            }
          />

          <TablePagination
            page={page}
            pageSize={pageSize}
            total={total}
            totalPages={totalPages}
            onPageChange={setPage}
            onPageSizeChange={changePageSize}
          />
        </Card>
      )}

      <ConfirmDialog
        open={statusTarget !== null}
        title={t(`shops.statusDialog.${dialogMode}.title`, {
          name: statusTarget?.name || statusTarget?.username || "",
        })}
        description={t(`shops.statusDialog.${dialogMode}.description`)}
        cancelLabel={t("common.cancel")}
        confirmLabel={t(`shops.statusDialog.${dialogMode}.confirm`)}
        confirmVariant={willBan ? "destructive" : "default"}
        isPending={updateStatus.isPending}
        onClose={() => setStatusTarget(null)}
        onConfirm={confirmStatusChange}
      />
    </div>
  )
}

function ShopTableSkeleton() {
  return (
    <>
      {Array.from({ length: 5 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-36" />
              <Skeleton className="h-3 w-24" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-40" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-16" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-8" />
              <Skeleton className="h-3 w-20" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-8" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex justify-end gap-2">
              <Skeleton className="h-7 w-14" />
              <Skeleton className="h-7 w-14" />
            </div>
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
