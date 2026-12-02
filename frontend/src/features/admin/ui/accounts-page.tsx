import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { useDebouncedValue } from "@/shared/hooks/use-debounced-value"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import { useTablePagination } from "@/shared/hooks/use-table-pagination"
import { formatDateTimeSeconds } from "@/shared/lib/format"
import { Button } from "@/shared/ui/button"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { DataTable } from "@/shared/ui/data-table"
import { createDataTableColumnHelper } from "@/shared/ui/data-table-config"
import { PageHeader } from "@/shared/ui/page-header"
import { PaginatedTableCard } from "@/shared/ui/paginated-table-card"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"
import { TableSkeleton } from "@/shared/ui/table-skeleton"
import { describeAdminError } from "../model/errors"
import { ALL, buildPageQuery, type AccountStatusFilter } from "../model/filters"
import { useUpdateAccountStatus } from "../model/mutations"
import { useAdminAccounts } from "../model/queries"
import type { AccountList, AdminShop, AdminUser } from "../types"
import { AccountFilters } from "./account-filters"
import { AccountStatusBadge } from "./account-status-badge"

type Account = AdminUser | AdminShop
const EMPTY_ACCOUNTS: Account[] = []
const column = createDataTableColumnHelper<Account>()

export function AdminUsersPage() {
  return <AccountsPage list="users" />
}

export function AdminShopsPage() {
  return <AccountsPage list="shops" />
}

function AccountsPage({ list }: { list: AccountList }) {
  const { t } = useTranslation("admin")
  useDocumentTitle(t(`documentTitle.${list}`))

  const [search, setSearch] = useState("")
  const [status, setStatus] = useState<AccountStatusFilter>(ALL)
  const [statusTarget, setStatusTarget] = useState<Account | null>(null)
  const pagination = useTablePagination()
  const { page, pageSize, onPageChange } = pagination
  const debouncedSearch = useDebouncedValue(search, 300)
  const query = useAdminAccounts(list, buildPageQuery({ page, pageSize, search: debouncedSearch, status }))
  const updateStatus = useUpdateAccountStatus(list)
  const accounts = query.data?.items ?? EMPTY_ACCOUNTS
  const total = query.data?.total ?? 0
  const isEmpty = debouncedSearch.trim() === "" && status === ALL && total === 0

  const columns = useMemo(() => column.columns([
    column.display({
      id: list === "users" ? "username" : "name",
      header: list === "users" ? t("users.table.user") : t("shops.table.shop"),
      cell: ({ row }) => <AccountName account={row.original} />,
    }),
    column.accessor("email", {
      header: t(`${list}.table.email`),
      meta: { cellClassName: "text-muted-foreground" },
      cell: ({ getValue }) => getValue() || "—",
    }),
    column.accessor("status", {
      header: t(`${list}.table.status`),
      cell: ({ getValue }) => <AccountStatusBadge status={getValue()} />,
    }),
    ...(list === "shops" ? [
      column.display({
        id: "products",
        header: t("shops.table.products"),
        meta: { cellClassName: "tabular-nums" },
        cell: ({ row: { original } }) => "product_count" in original && (
          <div className="flex flex-col gap-0.5">
            <span>{original.product_count}</span>
            <span className="text-xs text-muted-foreground">
              {t("shops.table.onShelfProducts", { count: original.on_shelf_product_count })}
            </span>
          </div>
        ),
      }),
      column.accessor((account) => "sku_count" in account ? account.sku_count : undefined, {
        id: "sku_count",
        header: t("shops.table.skus"),
        meta: { cellClassName: "tabular-nums" },
      }),
    ] : []),
    column.accessor("created_at", {
      header: t(`${list}.table.createdAt`),
      meta: { cellClassName: "text-muted-foreground tabular-nums" },
      cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
    }),
    column.display({
      id: "actions",
      header: t(`${list}.table.actions`),
      meta: { headerClassName: "text-right", cellClassName: "text-right" },
      cell: ({ row }) => {
        const account = row.original
        const willBan = account.status === "active"
        const statusButton = (
          <Button
            variant={willBan ? "destructive-ghost" : "outline"}
            size="sm"
            onClick={() => {
              updateStatus.reset()
              setStatusTarget(account)
            }}
          >
            {t(`${list}.actions.${willBan ? "ban" : "unban"}`)}
          </Button>
        )

        return list === "users" ? statusButton : (
          <div className="flex items-center justify-end gap-2">
            <Button variant="outline" size="sm" nativeButton={false} render={<Link to={`/admin/shops/${account.id}`} />}>
              {t("shops.actions.view")}
            </Button>
            {statusButton}
          </div>
        )
      },
    }),
  ]), [list, t, updateStatus])

  const willBan = statusTarget?.status === "active"
  const dialogKey = `${list}.statusDialog.${willBan ? "ban" : "activate"}` as const

  function confirmStatusChange() {
    if (!statusTarget) return
    updateStatus.mutate(
      { id: statusTarget.id, status: willBan ? "banned" : "active" },
      {
        onSuccess: () => {
          if (status !== ALL && accounts.length === 1 && page > 1) {
            onPageChange(page - 1)
          }
        },
        onSettled: () => setStatusTarget(null),
      },
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t(`${list}.title`)} />
      <PaginatedTableCard
        filters={
          <AccountFilters
            search={search}
            onSearchChange={(value) => {
              setSearch(value)
              onPageChange(1)
            }}
            status={status}
            onStatusChange={(value) => {
              setStatus(value)
              onPageChange(1)
            }}
            searchPlaceholder={t(`${list}.searchPlaceholder`)}
          />
        }
        error={query.error && (
          <QueryError
            title={t("common.loadError")}
            description={describeAdminError(query.error, t)}
            retryLabel={t("common.retry")}
            onRetry={query.refetch}
          />
        )}
        showErrorOutside={!query.data}
        pagination={{ ...pagination, total, totalPages: query.data?.total_pages ?? 0 }}
      >
        {updateStatus.error && (
          <div className="px-4 pt-4">
            <QueryError title={t("common.actionError")} description={describeAdminError(updateStatus.error, t)} />
          </div>
        )}
        <DataTable
          columns={columns}
          data={accounts}
          getRowId={(row) => String(row.id)}
          isPending={query.isPending}
          skeleton={<AccountTableSkeleton list={list} />}
          emptyTitle={isEmpty ? t(`${list}.empty.title`) : undefined}
          emptyDescription={t(isEmpty ? `${list}.empty.description` : `${list}.empty.filtered`)}
        />
      </PaginatedTableCard>

      <ConfirmDialog
        open={statusTarget !== null}
        title={t(`${dialogKey}.title`, {
          username: statusTarget?.username ?? "",
          name: statusTarget && "name" in statusTarget ? statusTarget.name || statusTarget.username : "",
        })}
        description={t(`${dialogKey}.description`)}
        cancelLabel={t("common.cancel")}
        confirmLabel={t(`${dialogKey}.confirm`)}
        confirmVariant={willBan ? "destructive" : "default"}
        isPending={updateStatus.isPending}
        onClose={() => setStatusTarget(null)}
        onConfirm={confirmStatusChange}
      />
    </div>
  )
}

function AccountName({ account }: { account: Account }) {
  if ("name" in account) {
    return (
      <div className="flex max-w-72 flex-col gap-0.5">
        <Link to={`/admin/shops/${account.id}`} className="truncate font-medium hover:underline">
          {account.name || account.username}
        </Link>
        <span className="truncate text-xs text-muted-foreground">{account.username}</span>
      </div>
    )
  }
  return (
    <div className="flex flex-col gap-0.5">
      <span className="font-medium">{account.username}</span>
      <span className="text-xs text-muted-foreground tabular-nums">#{account.id}</span>
    </div>
  )
}

function AccountTableSkeleton({ list }: { list: AccountList }) {
  const shops = list === "shops"
  return (
    <TableSkeleton
      rows={shops ? 5 : 6}
      cells={[
        <div key="account" className="flex flex-col gap-1.5">
          <Skeleton className={shops ? "h-4 w-36" : "h-4 w-28"} />
          <Skeleton className={shops ? "h-3 w-24" : "h-3 w-10"} />
        </div>,
        "h-4 w-40",
        "h-5 w-16",
        ...(shops ? [
          <div key="product-count" className="flex flex-col gap-1.5">
            <Skeleton className="h-4 w-8" />
            <Skeleton className="h-3 w-20" />
          </div>,
          "h-4 w-8",
        ] : []),
        "h-4 w-32",
        <div key="actions" className="flex justify-end gap-2">
          <Skeleton className={shops ? "h-7 w-14" : "h-7 w-16"} />
          {shops && <Skeleton className="h-7 w-14" />}
        </div>,
      ]}
    />
  )
}
