import { useMemo, useState } from "react"
import { AlertCircle } from "lucide-react"
import { useTranslation } from "react-i18next"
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
import { useUpdateUserStatus } from "../model/mutations"
import { useAdminUsers } from "../model/queries"
import type { AdminUser } from "../types"

const DEFAULT_PAGE_SIZE = 10
const EMPTY_USERS: AdminUser[] = []
const userColumnHelper = createDataTableColumnHelper<AdminUser>()

export default function AdminUsersPage() {
  const { t } = useTranslation("admin")
  useDocumentTitle(t("documentTitle.users"))

  const [search, setSearch] = useState("")
  const [statusFilter, setStatusFilter] = useState<AccountStatusFilter>(ALL)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE)
  const [statusTarget, setStatusTarget] = useState<AdminUser | null>(null)

  const debouncedSearch = useDebouncedValue(search, 300)
  const query = buildPageQuery({
    page,
    pageSize,
    search: debouncedSearch,
    status: statusFilter,
  })
  const usersQuery = useAdminUsers(query)
  const updateStatus = useUpdateUserStatus()
  const users = usersQuery.data?.items ?? EMPTY_USERS
  const total = usersQuery.data?.total ?? 0
  const totalPages = usersQuery.data?.total_pages ?? 0
  const hasFilters = debouncedSearch.trim() !== "" || statusFilter !== ALL

  const columns = useMemo(
    () =>
      userColumnHelper.columns([
        userColumnHelper.accessor("username", {
          header: t("users.table.user"),
          cell: ({ row }) => (
            <div className="flex flex-col gap-0.5">
              <span className="font-medium">{row.original.username}</span>
              <span className="text-xs text-muted-foreground tabular-nums">
                #{row.original.id}
              </span>
            </div>
          ),
        }),
        userColumnHelper.accessor("email", {
          header: t("users.table.email"),
          meta: { cellClassName: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() || "—",
        }),
        userColumnHelper.accessor("status", {
          header: t("users.table.status"),
          cell: ({ getValue }) => <AccountStatusBadge status={getValue()} />,
        }),
        userColumnHelper.accessor("created_at", {
          header: t("users.table.createdAt"),
          meta: { cellClassName: "text-muted-foreground tabular-nums" },
          cell: ({ getValue }) => formatDateTimeSeconds(getValue()),
        }),
        userColumnHelper.display({
          id: "actions",
          header: t("users.table.actions"),
          meta: {
            headerClassName: "text-right",
            cellClassName: "text-right",
          },
          cell: ({ row }) => {
            const user = row.original
            const willBan = user.status === "active"
            return (
              <Button
                variant={willBan ? "destructive-ghost" : "outline"}
                size="sm"
                onClick={() => {
                  updateStatus.reset()
                  setStatusTarget(user)
                }}
              >
                {willBan ? t("users.actions.ban") : t("users.actions.unban")}
              </Button>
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
      { userID: statusTarget.id, status: nextStatus },
      {
        onSuccess: () => {
          if (statusFilter !== ALL && users.length === 1 && page > 1) {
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
      <PageHeader title={t("users.title")} />

      {usersQuery.error && !usersQuery.data ? (
        <QueryError
          title={t("common.loadError")}
          description={describeAdminError(usersQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={usersQuery.refetch}
        />
      ) : (
        <Card className="gap-0 overflow-hidden p-0">
          <AccountFilters
            search={search}
            onSearchChange={changeSearch}
            status={statusFilter}
            onStatusChange={changeStatusFilter}
            searchPlaceholder={t("users.searchPlaceholder")}
          />

          {usersQuery.error ? (
            <div className="px-4 pt-4">
              <QueryError
                title={t("common.loadError")}
                description={describeAdminError(usersQuery.error, t)}
                retryLabel={t("common.retry")}
                onRetry={usersQuery.refetch}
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
            data={users}
            getRowId={(row) => String(row.id)}
            isPending={usersQuery.isPending}
            skeleton={<UserTableSkeleton />}
            emptyTitle={
              !hasFilters && total === 0 ? t("users.empty.title") : undefined
            }
            emptyDescription={
              !hasFilters && total === 0
                ? t("users.empty.description")
                : t("users.empty.filtered")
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
        title={t(`users.statusDialog.${dialogMode}.title`, {
          username: statusTarget?.username ?? "",
        })}
        description={t(`users.statusDialog.${dialogMode}.description`)}
        cancelLabel={t("common.cancel")}
        confirmLabel={t(`users.statusDialog.${dialogMode}.confirm`)}
        confirmVariant={willBan ? "destructive" : "default"}
        isPending={updateStatus.isPending}
        onClose={() => setStatusTarget(null)}
        onConfirm={confirmStatusChange}
      />
    </div>
  )
}

function UserTableSkeleton() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <TableRow key={index}>
          <TableCell className="px-4 py-3">
            <div className="flex flex-col gap-1.5">
              <Skeleton className="h-4 w-28" />
              <Skeleton className="h-3 w-10" />
            </div>
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-40" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-5 w-16" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <Skeleton className="h-4 w-32" />
          </TableCell>
          <TableCell className="px-4 py-3">
            <div className="flex justify-end">
              <Skeleton className="h-7 w-16" />
            </div>
          </TableCell>
        </TableRow>
      ))}
    </>
  )
}
