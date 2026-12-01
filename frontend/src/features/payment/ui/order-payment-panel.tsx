import { useEffect, useState } from "react"
import {
  CheckCircle2,
  CreditCard,
  LoaderCircle,
  ShieldCheck,
  XCircle,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { Badge } from "@/shared/ui/badge"
import { Button } from "@/shared/ui/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { QueryError } from "@/shared/ui/query-error"
import { formatDateTime, formatPriceCents } from "@/shared/lib/format"
import {
  describeClosePaymentError,
  describeStartPaymentError,
} from "../model/errors"
import { useClosePayment, useStartPayment } from "../model/mutations"
import { useOrderPayment } from "../model/queries"

const MIN_CHECKOUT_CREATE_MS = 60_000

type OrderPaymentPanelProps = {
  orderID: number
  orderStatus: "pending_payment" | "paid"
  amountCents: number
  expiresAt: string
  paidAt: string | null
  onPaymentSettled?: () => void
  onOrderCancelled?: () => void
  onCheckout?: (checkoutURL: string) => void
}

function openCheckout(checkoutURL: string) {
  window.location.assign(checkoutURL)
}

function PayNowButton({
  orderID,
  expiresAt,
  busy,
  preparing,
  onPay,
}: {
  orderID: number
  expiresAt: string
  busy: boolean
  preparing: boolean
  onPay: () => void
}) {
  const { t } = useTranslation("payment")
  const [now, setNow] = useState(Date.now)
  const deadline = Date.parse(expiresAt)
  const remaining = deadline - now
  const needsExistingCheckout = remaining < MIN_CHECKOUT_CREATE_MS
  const paymentQuery = useOrderPayment(orderID, {
    enabled: remaining > 0 && needsExistingCheckout,
  })

  useEffect(() => {
    if (!Number.isFinite(deadline)) return
    const scheduledAt = Date.now()
    const timers = [deadline - MIN_CHECKOUT_CREATE_MS, deadline].map(
      (boundary) =>
        window.setTimeout(
          () => setNow(Date.now()),
          Math.max(0, boundary - scheduledAt),
        ),
    )
    return () => timers.forEach((timer) => window.clearTimeout(timer))
  }, [deadline])

  const payment = paymentQuery.data
  const canPay =
    remaining > 0 &&
    payment?.status !== "closed" &&
    (!needsExistingCheckout ||
      payment?.status === "succeeded" ||
      payment?.awaiting_provider_result === true ||
      paymentQuery.isError)

  return (
    <Button
      type="button"
      size="lg"
      className="w-full"
      disabled={busy || !canPay}
      aria-busy={preparing}
      onClick={onPay}
    >
      {preparing ? (
        <LoaderCircle className="animate-spin" aria-hidden />
      ) : (
        <CreditCard aria-hidden />
      )}
      {preparing ? t("panel.preparing") : t("panel.payNow")}
    </Button>
  )
}

export function OrderPaymentPanel({
  orderID,
  orderStatus,
  amountCents,
  expiresAt,
  paidAt,
  onPaymentSettled,
  onOrderCancelled,
  onCheckout = openCheckout,
}: OrderPaymentPanelProps) {
  const { t } = useTranslation("payment")
  const startPayment = useStartPayment()
  const closePayment = useClosePayment()
  const [settled, setSettled] = useState(false)
  const [closed, setClosed] = useState(false)
  const [closeOpen, setCloseOpen] = useState(false)
  const paid = orderStatus === "paid" || settled
  const busy = startPayment.isPending || closePayment.isPending
  const error = startPayment.error ?? closePayment.error

  async function handlePay() {
    closePayment.reset()
    startPayment.reset()

    try {
      const outcome = await startPayment.mutateAsync(orderID)
      if (outcome.kind === "settled") {
        setSettled(true)
        onPaymentSettled?.()
        return
      }
      onCheckout(outcome.checkoutURL)
    } catch {
      // the mutation state renders the error
    }
  }

  async function handleClose() {
    startPayment.reset()
    closePayment.reset()

    try {
      const outcome = await closePayment.mutateAsync(orderID)
      setCloseOpen(false)
      if (outcome.kind === "settled") {
        setSettled(true)
        onPaymentSettled?.()
        return
      }
      setClosed(true)
      onOrderCancelled?.()
    } catch {
      // the mutation state renders the error
      setCloseOpen(false)
    }
  }

  function dismissError() {
    startPayment.reset()
    closePayment.reset()
  }

  return (
    <Card className="gap-4">
      <CardHeader className="flex-row items-center justify-between gap-3">
        <CardTitle>{t("panel.title")}</CardTitle>
        <Badge
          variant={paid ? "secondary" : closed ? "destructive" : "outline"}
        >
          {paid
            ? t("status.paid")
            : closed
              ? t("status.cancelled")
              : t("status.pending")}
        </Badge>
      </CardHeader>
      <CardContent className="space-y-4" aria-live="polite">
        {paid ? (
          <div className="space-y-3">
            <div className="flex items-start gap-3">
              <CheckCircle2
                className="mt-0.5 size-5 text-success"
                aria-hidden
              />
              <div className="space-y-1">
                <p className="font-medium">{t("panel.paidTitle")}</p>
                <p className="text-sm text-muted-foreground">
                  {t("panel.paidDescription")}
                </p>
              </div>
            </div>
            {paidAt ? (
              <p className="text-sm text-muted-foreground">
                {t("panel.paidAt", { date: formatDateTime(paidAt) })}
              </p>
            ) : null}
          </div>
        ) : closed ? (
          <div className="flex items-start gap-3">
            <XCircle
              className="mt-0.5 size-5 text-destructive"
              aria-hidden
            />
            <div className="space-y-1">
              <p className="font-medium">{t("panel.closedTitle")}</p>
              <p className="text-sm text-muted-foreground">
                {t("panel.closedDescription")}
              </p>
            </div>
          </div>
        ) : (
          <>
            <div className="space-y-1">
              <p className="text-sm text-muted-foreground">
                {t("panel.amountDue")}
              </p>
              <p className="font-heading text-2xl font-semibold tracking-tight tabular-nums">
                {formatPriceCents(amountCents)}
              </p>
              <p className="text-sm text-muted-foreground">
                {t("panel.payBefore", {
                  date: formatDateTime(expiresAt),
                })}
              </p>
            </div>

            <PayNowButton
              key={expiresAt}
              orderID={orderID}
              expiresAt={expiresAt}
              busy={busy}
              preparing={startPayment.isPending}
              onPay={() => void handlePay()}
            />

            <Button
              type="button"
              variant="outline"
              className="w-full"
              disabled={busy}
              onClick={() => setCloseOpen(true)}
            >
              <XCircle aria-hidden />
              {t("panel.closeAction")}
            </Button>

            <p className="flex items-start gap-2 text-xs leading-relaxed text-muted-foreground">
              <ShieldCheck className="mt-0.5 size-3.5 shrink-0" aria-hidden />
              {t("panel.redirectHint")}
            </p>
          </>
        )}
      </CardContent>

      {error ? (
        <CardContent>
          <QueryError
            title={
              closePayment.error
                ? t("errors.closeTitle")
                : t("errors.title")
            }
            description={
              closePayment.error
                ? describeClosePaymentError(error, t)
                : describeStartPaymentError(error, t)
            }
            retryLabel={t("actions.dismiss")}
            onRetry={dismissError}
          />
        </CardContent>
      ) : null}

      <ConfirmDialog
        open={closeOpen}
        title={t("panel.closeDialog.title")}
        description={t("panel.closeDialog.description", { id: orderID })}
        cancelLabel={t("panel.closeDialog.keep")}
        confirmLabel={
          closePayment.isPending
            ? t("panel.closeDialog.closing")
            : t("panel.closeDialog.confirm")
        }
        confirmVariant="destructive"
        isPending={busy}
        onClose={() => setCloseOpen(false)}
        onConfirm={() => void handleClose()}
      />
    </Card>
  )
}
