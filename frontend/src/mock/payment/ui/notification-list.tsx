import { useTranslation } from "react-i18next"
import { MockNotificationList } from "@/mock/shared/mock-notification-list"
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
      namespace="mockpayment"
      pendingMessage={t("detail.notifications.emptyPending")}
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
      describeRetryError={(error) => describeNotificationError(error, t)}
    />
  )
}
