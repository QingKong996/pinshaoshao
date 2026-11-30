import { useRef } from "react"
import { useTranslation } from "react-i18next"
import { Link, useNavigate } from "react-router"
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert"
import { Button } from "@/shared/ui/button"
import {
  checkoutSignature,
  directCheckoutSignature,
} from "../model/checkout-attempt"
import type { CheckoutFormValues } from "../model/checkout-form"
import { isCheckoutConflict } from "../model/errors"
import { useCreateDirectOrder, useCreateOrder } from "../model/mutations"
import { useCheckoutAttempt } from "../model/use-checkout-attempt"
import type { CheckoutLine, CheckoutSavedAddress } from "../types"
import { CheckoutView } from "./checkout-view"

export type DirectCheckoutMode = {
  type: "direct"
  skuID: number
  quantity: number
  attemptStorageKey: string
  canStartNew: boolean
}

export type CheckoutMode = { type: "cart" } | DirectCheckoutMode

export type CheckoutPageProps = {
  items: CheckoutLine[]
  mode?: CheckoutMode
  savedAddresses?: CheckoutSavedAddress[]
  cartAttemptStorageKey?: string
  backHref?: string
  cartChangeNeedsConfirmation?: boolean
  onConfirmCartChanges?: () => void
  onCartConflict?: () => Promise<void>
  onOrderCreated?: () => void
}

export function CheckoutPage(props: CheckoutPageProps) {
  if (props.mode?.type === "direct") {
    return <DirectCheckoutFlow {...props} mode={props.mode} />
  }
  return <CartCheckoutFlow {...props} />
}

function CartCheckoutFlow({
  items,
  savedAddresses = [],
  cartAttemptStorageKey,
  backHref = "/cart",
  cartChangeNeedsConfirmation = false,
  onConfirmCartChanges,
  onCartConflict,
  onOrderCreated,
}: CheckoutPageProps) {
  const { t } = useTranslation("order")
  const navigate = useNavigate()
  const createOrder = useCreateOrder(onOrderCreated)
  const cartAttempt = useCheckoutAttempt(cartAttemptStorageKey)

  async function submitCartOrder(
    values: CheckoutFormValues,
    startNew = false,
  ) {
    if (cartChangeNeedsConfirmation || items.length === 0) {
      return
    }
    const payload = {
      items: items.map((item) => ({
        cart_item_id: item.id,
        quantity: item.quantity,
      })),
      ...values,
    }
    const signature = await checkoutSignature(payload)
    const resolved = cartAttempt.resolveAttempt(signature, { startNew })
    if (resolved.status !== "ready") {
      return
    }

    const checkoutKey = resolved.attempt.key
    try {
      const order = await createOrder.mutateAsync({
        checkout_key: checkoutKey,
        ...payload,
      })
      cartAttempt.completeAttempt(checkoutKey)
      navigate(`/orders/${order.id}`, { replace: true })
    } catch (error) {
      if (isCheckoutConflict(error)) {
        await onCartConflict?.()
      }
    }
  }

  return (
    <CheckoutView
      items={items}
      savedAddresses={savedAddresses}
      backHref={backHref}
      backLabel={t("checkout.backToCart")}
      emptyDescription={t("checkout.empty.description")}
      emptyActionLabel={t("checkout.empty.action")}
      summaryNotice={t("checkout.summary.notice")}
      showEmpty={items.length === 0}
      error={createOrder.error}
      onDismissError={() => createOrder.reset()}
      isPending={createOrder.isPending}
      submitLabel={t("checkout.form.submit")}
      submitDisabled={cartChangeNeedsConfirmation}
      secondaryAction={
        cartAttempt.mismatch && !cartChangeNeedsConfirmation
          ? {
              label: t("checkout.cartAttempt.startNew"),
              onSubmit: (values) => submitCartOrder(values, true),
            }
          : undefined
      }
      banners={
        <>
          {cartChangeNeedsConfirmation ? (
            <Alert>
              <AlertTitle>{t("checkout.cartChanged.title")}</AlertTitle>
              <AlertDescription className="flex flex-col items-start gap-3">
                <span>{t("checkout.cartChanged.description")}</span>
                {items.length > 0 ? (
                  <Button type="button" onClick={onConfirmCartChanges}>
                    {t("checkout.cartChanged.confirm")}
                  </Button>
                ) : null}
              </AlertDescription>
            </Alert>
          ) : null}
          {cartAttempt.attempt ? (
            <AttemptBanner
              title={t("checkout.cartAttempt.title")}
              description={t(
                cartAttempt.mismatch
                  ? "checkout.cartAttempt.mismatch"
                  : "checkout.cartAttempt.description",
              )}
              viewOrdersLabel={t("checkout.cartAttempt.viewOrders")}
            />
          ) : null}
        </>
      }
      onSubmit={(values) => submitCartOrder(values)}
    />
  )
}

function DirectCheckoutFlow({
  items,
  mode,
  savedAddresses = [],
  backHref = "/",
  onOrderCreated,
}: CheckoutPageProps & { mode: DirectCheckoutMode }) {
  const { t } = useTranslation("order")
  const navigate = useNavigate()
  const createDirectOrder = useCreateDirectOrder(onOrderCreated)
  const directAttempt = useCheckoutAttempt(mode.attemptStorageKey)
  const submitting = useRef(false)

  async function submitDirectOrder(
    values: CheckoutFormValues,
    startNew = false,
  ) {
    if (submitting.current) {
      return
    }
    submitting.current = true
    try {
      const payload = {
        sku_id: mode.skuID,
        quantity: mode.quantity,
        ...values,
      }
      const signature = await directCheckoutSignature(payload)
      const resolved = directAttempt.resolveAttempt(signature, {
        startNew,
        requireExisting: !mode.canStartNew,
      })
      if (resolved.status !== "ready") {
        return
      }

      const checkoutKey = resolved.attempt.key
      const order = await createDirectOrder
        .mutateAsync({
          checkout_key: checkoutKey,
          ...payload,
        })
        .catch(() => null)
      if (!order) {
        return
      }
      directAttempt.completeAttempt(checkoutKey)
      navigate(`/orders/${order.id}`, { replace: true })
    } finally {
      submitting.current = false
    }
  }

  return (
    <CheckoutView
      items={items}
      savedAddresses={savedAddresses}
      backHref={backHref}
      backLabel={t("checkout.backToProduct")}
      emptyDescription={t("checkout.direct.invalidDescription")}
      emptyActionLabel={t("checkout.backToProduct")}
      summaryNotice={t("checkout.summary.directNotice")}
      showEmpty={items.length === 0 && !directAttempt.attempt}
      error={createDirectOrder.error}
      onDismissError={() => createDirectOrder.reset()}
      isPending={createDirectOrder.isPending}
      submitLabel={
        directAttempt.attempt
          ? t("checkout.directAttempt.retry")
          : t("checkout.form.submit")
      }
      secondaryAction={
        mode.canStartNew && directAttempt.attempt
          ? {
              label: t("checkout.directAttempt.startNew"),
              onSubmit: (values) => submitDirectOrder(values, true),
            }
          : undefined
      }
      banners={
        directAttempt.attempt ? (
          <AttemptBanner
            title={t("checkout.directAttempt.title")}
            description={t(
              directAttempt.mismatch
                ? "checkout.directAttempt.mismatch"
                : "checkout.directAttempt.description",
            )}
            viewOrdersLabel={t("checkout.directAttempt.viewOrders")}
          />
        ) : null
      }
      onSubmit={(values) => submitDirectOrder(values)}
    />
  )
}

function AttemptBanner({
  title,
  description,
  viewOrdersLabel,
}: {
  title: string
  description: string
  viewOrdersLabel: string
}) {
  return (
    <Alert>
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-3">
        <span>{description}</span>
        <Link to="/orders" className="underline">
          {viewOrdersLabel}
        </Link>
      </AlertDescription>
    </Alert>
  )
}
