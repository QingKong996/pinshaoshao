import { useTranslation } from "react-i18next"
import {
  MockNotificationList,
  MockNotificationStatusBadge,
} from "@/mock/shared/mock-notification-list"
import { describeNotificationError } from "../model/errors"
import { useRetryMockShipmentNotification } from "../model/mutations"
import { useMockShipmentNotifications } from "../model/queries"

export function NotificationList({
  shipmentNo,
  isActive,
}: {
  shipmentNo: string
  isActive: boolean
}) {
  const { t } = useTranslation("mocklogistics")
  const notifications = useMockShipmentNotifications(shipmentNo, isActive)
  const retryNotification = useRetryMockShipmentNotification(shipmentNo)

  return (
    <MockNotificationList
      notifications={{
        items: notifications.data?.items ?? [],
        isPending: notifications.isPending,
        isFetching: notifications.isFetching,
        error: notifications.error,
        refetch: notifications.refetch,
      }}
      retry={{
        error: retryNotification.error,
        isPending: retryNotification.isPending,
        reset: retryNotification.reset,
        retry: (notification) => retryNotification.mutate(notification.id),
      }}
      labels={{
        title: t("detail.notifications.title"),
        description: t("detail.notifications.description"),
        refresh: t("actions.refresh"),
        retryTitle: t("errors.retryTitle"),
        retryAction: t("actions.retry"),
        retryingAction: t("actions.retrying"),
        dismissAction: t("actions.dismiss"),
        retryLabel: t("actions.retry"),
        notificationsTitle: t("errors.notificationsTitle"),
        loadError: t("errors.loadNotifications"),
        emptyPending: t("detail.notifications.empty"),
        empty: t("detail.notifications.empty"),
        eventId: t("detail.notifications.eventId"),
        targetURL: t("detail.notifications.targetURL"),
        attempts: t("detail.notifications.attempts"),
        nextAttempt: t("detail.notifications.nextAttempt"),
        lastAttempt: t("detail.notifications.lastAttempt"),
        deliveredAt: t("detail.notifications.deliveredAt"),
        lastError: t("detail.notifications.lastError"),
      }}
      describeRetryError={(error) => describeNotificationError(error, t)}
      formatAttempts={(attempts, max) =>
        t("detail.notifications.attemptValue", { attempts, max })
      }
      renderStatus={(status) => (
        <MockNotificationStatusBadge
          status={status}
          label={t(`notificationStatus.${status}`)}
        />
      )}
    />
  )
}
