import { useTranslation } from "react-i18next"
import { MockNotificationList } from "@/mock/shared/mock-notification-list"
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
      namespace="mocklogistics"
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
      describeRetryError={(error) => describeNotificationError(error, t)}
    />
  )
}
