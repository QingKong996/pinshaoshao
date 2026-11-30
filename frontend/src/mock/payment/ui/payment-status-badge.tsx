import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import type { PaymentStatus } from "../dto/payment"

const PAYMENT_STATUS_CLASS: Record<PaymentStatus, string> = {
  pending:
    "border-amber-600/20 bg-amber-500/10 text-amber-700 dark:text-amber-300",
  paid: "border-emerald-600/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
  closed: "border-border bg-muted text-muted-foreground",
}

export function PaymentStatusBadge({ status }: { status: PaymentStatus }) {
  const { t } = useTranslation("mockpayment")
  return (
    <Badge variant="outline" className={PAYMENT_STATUS_CLASS[status]}>
      {t(`status.${status}`)}
    </Badge>
  )
}
