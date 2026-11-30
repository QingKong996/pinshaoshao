import { useTranslation } from "react-i18next"
import {
  MockNotificationList,
  MockNotificationStatusBadge,
} from "@/mock/shared/mock-notification-list"
import type { PaymentStatus } from "../dto/payment"
import { describeNotificationError } from "../model/errors"
import { useRetryMockPaymentNotification } from "../model/mutations"
import { useMockPaymentNotifications } from "../model/queries"

export function NotificationList({
  paymentNo,
  paymentStatus,
}: {
  paymentNo: string
  paymentStatus: PaymentStatus
}) {
  const { t } = useTranslation("mockpayment")
  const notifications = useMockPaymentNotifications(paymentNo, paymentStatus)
  const retryNotification = useRetryMockPaymentNotification(paymentNo)

  return (
    <MockNotificationList
      enabled={paymentStatus === "paid"}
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
        retry: () => retryNotification.mutate(),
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
        emptyPending: t("detail.notifications.emptyPending"),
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
