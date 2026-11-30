import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import type { PaymentStatus } from "../dto/payment"

const PAYMENT_STATUS_VARIANT: Record<
  PaymentStatus,
  "warning" | "success" | "outline"
> = {
  pending: "warning",
  paid: "success",
  closed: "outline",
}

export function PaymentStatusBadge({ status }: { status: PaymentStatus }) {
  const { t } = useTranslation("mockpayment")
  return (
    <Badge variant={PAYMENT_STATUS_VARIANT[status]}>
      {t(`status.${status}`)}
    </Badge>
  )
}
