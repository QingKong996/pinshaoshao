import { LoaderCircle, RefreshCw, RotateCcw } from "lucide-react"
import { useTranslation } from "react-i18next"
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

type MockNotificationStatus =
  | "pending"
  | "delivering"
  | "succeeded"
  | "exhausted"

const NOTIFICATION_STATUS_VARIANT: Record<
  MockNotificationStatus,
  "warning" | "info" | "success" | "destructive"
> = {
  pending: "warning",
  delivering: "info",
  succeeded: "success",
  exhausted: "destructive",
}

type MockNotificationItem = {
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

type MockNotificationListProps<T extends MockNotificationItem> = {
  namespace: "mockpayment" | "mocklogistics"
  enabled?: boolean
  pendingMessage?: string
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
  describeRetryError: (error: unknown) => string
}

export function MockNotificationList<T extends MockNotificationItem>({
  namespace,
  enabled = true,
  pendingMessage,
  notifications,
  retry,
  describeRetryError,
}: MockNotificationListProps<T>) {
  const { t } = useTranslation(namespace)

  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-4">
        <div className="space-y-1">
          <CardTitle>{t("detail.notifications.title")}</CardTitle>
          <CardDescription>{t("detail.notifications.description")}</CardDescription>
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
          {t("actions.refresh")}
        </Button>
      </CardHeader>
      <CardContent className="space-y-4">
        {retry.error ? (
          <QueryError
            title={t("errors.retryTitle")}
            description={describeRetryError(retry.error)}
            retryLabel={t("actions.dismiss")}
            onRetry={retry.reset}
          />
        ) : null}

        {!enabled ? (
          <EmptyNotifications message={pendingMessage ?? t("detail.notifications.empty")} />
        ) : notifications.isPending ? (
          <div className="space-y-3">
            <Skeleton className="h-32 rounded-xl" />
            <Skeleton className="h-32 rounded-xl" />
          </div>
        ) : notifications.error ? (
          <QueryError
            title={t("errors.notificationsTitle")}
            description={t("errors.loadNotifications")}
            retryLabel={t("actions.retry")}
            onRetry={() => void notifications.refetch()}
          />
        ) : notifications.items.length === 0 ? (
          <EmptyNotifications message={t("detail.notifications.empty")} />
        ) : (
          <ul className="grid gap-4">
            {notifications.items.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
                namespace={namespace}
                isRetrying={retry.isPending}
                onRetry={() => retry.retry(notification)}
              />
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}

function NotificationItem({
  notification,
  namespace,
  isRetrying,
  onRetry,
}: {
  notification: MockNotificationItem
  namespace: "mockpayment" | "mocklogistics"
  isRetrying: boolean
  onRetry: () => void
}) {
  const { t } = useTranslation(namespace)
  const showNextAttempt =
    notification.status === "pending" || notification.status === "delivering"

  return (
    <li className="rounded-xl border bg-muted/20 p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={NOTIFICATION_STATUS_VARIANT[notification.status]}>
              {t(`notificationStatus.${notification.status}`)}
            </Badge>
            <code className="rounded bg-muted px-1.5 py-0.5 text-xs">
              {notification.event_type}
            </code>
          </div>
          <p className="break-all font-mono text-xs text-muted-foreground">
            {t("detail.notifications.eventId")}: {notification.event_id}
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
            {t(isRetrying ? "actions.retrying" : "actions.retry")}
          </Button>
        ) : null}
      </div>

      <dl className="mt-4 grid gap-4 border-t pt-4 sm:grid-cols-2">
        <NotificationField
          label={t("detail.notifications.targetURL")}
          value={notification.target_url}
          mono
        />
        <NotificationField
          label={t("detail.notifications.attempts")}
          value={t("detail.notifications.attemptValue", {
            attempts: notification.attempt_count,
            max: notification.max_attempts,
          })}
        />
        {showNextAttempt && notification.next_attempt_at ? (
          <NotificationField
            label={t("detail.notifications.nextAttempt")}
            value={formatDateTime(notification.next_attempt_at)}
          />
        ) : null}
        {notification.last_attempt_at ? (
          <NotificationField
            label={t("detail.notifications.lastAttempt")}
            value={formatDateTime(notification.last_attempt_at)}
          />
        ) : null}
        {notification.delivered_at ? (
          <NotificationField
            label={t("detail.notifications.deliveredAt")}
            value={formatDateTime(notification.delivered_at)}
          />
        ) : null}
        {notification.last_error ? (
          <NotificationField
            label={t("detail.notifications.lastError")}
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
