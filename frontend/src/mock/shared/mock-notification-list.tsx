import type { ReactNode } from "react"
import { LoaderCircle, RefreshCw, RotateCcw } from "lucide-react"
import { Badge } from "@/shared/ui/badge"
import { Button } from "@/shared/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"
import { formatDateTime } from "@/shared/lib/format"

export type MockNotificationStatus =
  | "pending"
  | "delivering"
  | "succeeded"
  | "exhausted"

const NOTIFICATION_STATUS_CLASS: Record<MockNotificationStatus, string> = {
  pending:
    "border-amber-600/20 bg-amber-500/10 text-amber-700 dark:text-amber-300",
  delivering:
    "border-sky-600/20 bg-sky-500/10 text-sky-700 dark:text-sky-300",
  succeeded:
    "border-emerald-600/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
  exhausted:
    "border-rose-600/20 bg-rose-500/10 text-rose-700 dark:text-rose-300",
}

export function MockNotificationStatusBadge({
  status,
  label,
}: {
  status: MockNotificationStatus
  label: string
}) {
  return (
    <Badge variant="outline" className={NOTIFICATION_STATUS_CLASS[status]}>
      {label}
    </Badge>
  )
}

export type MockNotificationItem = {
  id: number
  event_id: string
  event_type: string
  target_url: string
  status: MockNotificationStatus
  attempt_count: number
  max_attempts: number
  next_attempt_at?: string | null
  last_attempt_at?: string | null
  delivered_at?: string | null
  last_error?: string | null
}

export type NotificationListLabels = {
  title: string
  description: string
  refresh: string
  retryTitle: string
  retryAction: string
  retryingAction: string
  dismissAction: string
  retryLabel: string
  notificationsTitle: string
  loadError: string
  emptyPending: string
  empty: string
  eventId: string
  targetURL: string
  attempts: string
  nextAttempt: string
  lastAttempt: string
  deliveredAt: string
  lastError: string
}

type MockNotificationListProps<T extends MockNotificationItem> = {
  enabled?: boolean
  notifications: {
    items: T[]
    isPending: boolean
    isFetching: boolean
    error: unknown
    refetch: () => unknown
  }
  retry: {
    error: unknown
    isPending: boolean
    reset: () => void
    retry: (notification: T) => void
  }
  labels: NotificationListLabels
  describeRetryError: (error: unknown) => string
  formatAttempts: (attempts: number, max: number) => string
  renderStatus: (status: T["status"]) => ReactNode
}

export function MockNotificationList<T extends MockNotificationItem>({
  enabled = true,
  notifications,
  retry,
  labels,
  describeRetryError,
  formatAttempts,
  renderStatus,
}: MockNotificationListProps<T>) {
  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-4">
        <div className="space-y-1">
          <CardTitle>{labels.title}</CardTitle>
          <CardDescription>{labels.description}</CardDescription>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={!enabled || notifications.isFetching}
          onClick={() => void notifications.refetch()}
        >
          <RefreshCw
            className={notifications.isFetching ? "animate-spin" : undefined}
            aria-hidden
          />
          {labels.refresh}
        </Button>
      </CardHeader>
      <CardContent className="space-y-4">
        {retry.error ? (
          <QueryError
            title={labels.retryTitle}
            description={describeRetryError(retry.error)}
            retryLabel={labels.dismissAction}
            onRetry={retry.reset}
          />
        ) : null}

        {!enabled ? (
          <EmptyNotifications message={labels.emptyPending} />
        ) : notifications.isPending ? (
          <div className="space-y-3">
            <Skeleton className="h-32 rounded-xl" />
            <Skeleton className="h-32 rounded-xl" />
          </div>
        ) : notifications.error ? (
          <QueryError
            title={labels.notificationsTitle}
            description={labels.loadError}
            retryLabel={labels.retryLabel}
            onRetry={() => void notifications.refetch()}
          />
        ) : notifications.items.length === 0 ? (
          <EmptyNotifications message={labels.empty} />
        ) : (
          <ul className="grid gap-4">
            {notifications.items.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
                labels={labels}
                formatAttempts={formatAttempts}
                isRetrying={retry.isPending}
                onRetry={() => retry.retry(notification)}
                renderStatus={renderStatus}
              />
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}

function NotificationItem<T extends MockNotificationItem>({
  notification,
  labels,
  formatAttempts,
  isRetrying,
  onRetry,
  renderStatus,
}: {
  notification: T
  labels: NotificationListLabels
  formatAttempts: (attempts: number, max: number) => string
  isRetrying: boolean
  onRetry: () => void
  renderStatus: (status: T["status"]) => ReactNode
}) {
  const showNextAttempt =
    notification.status === "pending" || notification.status === "delivering"

  return (
    <li className="rounded-xl border bg-muted/20 p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            {renderStatus(notification.status)}
            <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
              {notification.event_type}
            </code>
          </div>
          <p className="break-all font-mono text-xs text-muted-foreground">
            {labels.eventId}: {notification.event_id}
          </p>
        </div>
        {notification.status === "exhausted" ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={isRetrying}
            onClick={onRetry}
          >
            {isRetrying ? (
              <LoaderCircle className="animate-spin" aria-hidden />
            ) : (
              <RotateCcw aria-hidden />
            )}
            {isRetrying ? labels.retryingAction : labels.retryAction}
          </Button>
        ) : null}
      </div>

      <dl className="mt-4 grid gap-4 border-t pt-4 sm:grid-cols-2">
        <NotificationField
          label={labels.targetURL}
          value={notification.target_url}
          mono
        />
        <NotificationField
          label={labels.attempts}
          value={formatAttempts(
            notification.attempt_count,
            notification.max_attempts,
          )}
        />
        {showNextAttempt && notification.next_attempt_at ? (
          <NotificationField
            label={labels.nextAttempt}
            value={formatDateTime(notification.next_attempt_at)}
          />
        ) : null}
        {notification.last_attempt_at ? (
          <NotificationField
            label={labels.lastAttempt}
            value={formatDateTime(notification.last_attempt_at)}
          />
        ) : null}
        {notification.delivered_at ? (
          <NotificationField
            label={labels.deliveredAt}
            value={formatDateTime(notification.delivered_at)}
          />
        ) : null}
        {notification.last_error ? (
          <NotificationField
            label={labels.lastError}
            value={notification.last_error}
            mono
            className="sm:col-span-2"
          />
        ) : null}
      </dl>
    </li>
  )
}

function NotificationField({
  label,
  value,
  mono = false,
  className,
}: {
  label: string
  value: string
  mono?: boolean
  className?: string
}) {
  return (
    <div className={`min-w-0 space-y-1 ${className ?? ""}`}>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd
        className={`break-all text-sm font-medium ${mono ? "font-mono text-xs" : ""}`}
      >
        {value}
      </dd>
    </div>
  )
}

function EmptyNotifications({ message }: { message: string }) {
  return (
    <div className="rounded-xl border border-dashed px-4 py-10 text-center text-sm text-muted-foreground">
      {message}
    </div>
  )
}
