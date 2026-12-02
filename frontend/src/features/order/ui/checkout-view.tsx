import { useState, type ReactNode } from "react"
import { zodResolver } from "@hookform/resolvers/zod"
import { LoaderCircle, ShoppingBag } from "lucide-react"
import { useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { Button } from "@/shared/ui/button"
import { buttonVariants } from "@/shared/ui/button-variants"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/shared/ui/field"
import { Input } from "@/shared/ui/input"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/shared/ui/select"
import { Textarea } from "@/shared/ui/textarea"
import { formatPriceCents, formatSpecs } from "@/shared/lib/format"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import {
  INITIAL_CHECKOUT_VALUES,
  checkoutFormSchema,
  translateCheckoutValidationMessage,
  type CheckoutFormValues,
} from "../model/checkout-form"
import { describeCheckoutError } from "../model/errors"
import type { CheckoutLine, CheckoutSavedAddress } from "../types"

type CheckoutViewProps = {
  items: CheckoutLine[]
  savedAddresses: CheckoutSavedAddress[]
  backHref: string
  backLabel: string
  emptyDescription: string
  emptyActionLabel: string
  summaryNotice: string
  showEmpty: boolean
  error: unknown
  onDismissError: () => void
  isPending: boolean
  submitLabel: string
  submitDisabled?: boolean
  secondaryAction?: {
    label: string
    onSubmit: (values: CheckoutFormValues) => Promise<void>
  }
  banners?: ReactNode
  onSubmit: (values: CheckoutFormValues) => Promise<void>
}

export function CheckoutView({
  items,
  savedAddresses,
  backHref,
  backLabel,
  emptyDescription,
  emptyActionLabel,
  summaryNotice,
  showEmpty,
  error,
  onDismissError,
  isPending,
  submitLabel,
  submitDisabled = false,
  secondaryAction,
  banners,
  onSubmit,
}: CheckoutViewProps) {
  const { t } = useTranslation("order")
  useDocumentTitle(t("checkout.documentTitle"))

  const initialAddress =
    savedAddresses.find((candidate) => candidate.is_default) ??
    savedAddresses[0]
  const [selectedAddressID, setSelectedAddressID] = useState<number | null>(
    () => initialAddress?.id ?? null,
  )
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<CheckoutFormValues>({
    resolver: zodResolver(checkoutFormSchema),
    defaultValues: initialAddress
      ? savedAddressFormValues(initialAddress)
      : INITIAL_CHECKOUT_VALUES,
  })

  function selectSavedAddress(value: string | null) {
    if (value === null) {
      return
    }
    const address = savedAddresses.find(
      (candidate) => candidate.id === Number(value),
    )
    if (!address) {
      return
    }
    setSelectedAddressID(address.id)
    reset(savedAddressFormValues(address))
  }

  const totalCents = items.reduce(
    (total, item) => total + BigInt(item.line_total_cents),
    0n,
  )
  const busy = isSubmitting || isPending

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t("checkout.title")}
        description={t("checkout.description")}
        actions={
          <Link
            to={backHref}
            className={buttonVariants({ variant: "outline", size: "sm" })}
          >
            {backLabel}
          </Link>
        }
      />

      {error ? (
        <QueryError
          title={t("errors.checkoutTitle")}
          description={describeCheckoutError(error, t)}
          retryLabel={t("errors.dismiss")}
          onRetry={onDismissError}
        />
      ) : null}

      {banners}

      {showEmpty ? (
        <Card className="items-center gap-3 px-6 py-14 text-center">
          <ShoppingBag
            className="size-10 text-muted-foreground"
            aria-hidden
          />
          <div className="space-y-1">
            <h2 className="font-heading text-lg font-medium">
              {t("checkout.empty.title")}
            </h2>
            <p className="text-muted-foreground">{emptyDescription}</p>
          </div>
          <Link to={backHref} className={buttonVariants()}>
            {emptyActionLabel}
          </Link>
        </Card>
      ) : (
        <div className="grid items-start gap-6 lg:layout-content-summary">
          <Card>
            <CardHeader>
              <CardTitle>{t("checkout.form.title")}</CardTitle>
            </CardHeader>
            <CardContent>
              <form
                id="checkout-form"
                onSubmit={(event) => handleSubmit(onSubmit)(event)}
                className="flex flex-col gap-5"
              >
                <FieldGroup>
                  {savedAddresses.length > 0 ? (
                    <Field>
                      <FieldLabel htmlFor="checkout-saved-address">
                        {t("checkout.form.savedAddress.label")}
                      </FieldLabel>
                      <Select
                        items={savedAddresses.map((address) => ({
                          value: String(address.id),
                          label: `${address.receiver_name} · ${address.shipping_address}`,
                        }))}
                        value={
                          selectedAddressID === null
                            ? null
                            : String(selectedAddressID)
                        }
                        onValueChange={selectSavedAddress}
                      >
                        <SelectTrigger
                          id="checkout-saved-address"
                          className="w-full"
                          aria-label={t("checkout.form.savedAddress.label")}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {savedAddresses.map((address) => (
                            <SelectItem
                              key={address.id}
                              value={String(address.id)}
                            >
                              {address.receiver_name} ·{" "}
                              {address.shipping_address}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </Field>
                  ) : null}

                  <Field data-invalid={errors.receiver_name ? true : undefined}>
                    <FieldLabel htmlFor="checkout-receiver-name">
                      {t("checkout.form.receiverName")}
                    </FieldLabel>
                    <Input
                      id="checkout-receiver-name"
                      autoComplete="name"
                      aria-invalid={errors.receiver_name ? true : undefined}
                      {...register("receiver_name")}
                    />
                    {errors.receiver_name ? (
                      <FieldError>
                        {translateCheckoutValidationMessage(
                          errors.receiver_name.message,
                          t,
                        )}
                      </FieldError>
                    ) : null}
                  </Field>

                  <Field
                    data-invalid={errors.receiver_phone ? true : undefined}
                  >
                    <FieldLabel htmlFor="checkout-receiver-phone">
                      {t("checkout.form.receiverPhone")}
                    </FieldLabel>
                    <Input
                      id="checkout-receiver-phone"
                      autoComplete="tel"
                      aria-invalid={errors.receiver_phone ? true : undefined}
                      {...register("receiver_phone")}
                    />
                    {errors.receiver_phone ? (
                      <FieldError>
                        {translateCheckoutValidationMessage(
                          errors.receiver_phone.message,
                          t,
                        )}
                      </FieldError>
                    ) : null}
                  </Field>

                  <Field
                    data-invalid={errors.shipping_address ? true : undefined}
                  >
                    <FieldLabel htmlFor="checkout-shipping-address">
                      {t("checkout.form.shippingAddress")}
                    </FieldLabel>
                    <Textarea
                      id="checkout-shipping-address"
                      autoComplete="street-address"
                      rows={3}
                      aria-invalid={errors.shipping_address ? true : undefined}
                      {...register("shipping_address")}
                    />
                    {errors.shipping_address ? (
                      <FieldError>
                        {translateCheckoutValidationMessage(
                          errors.shipping_address.message,
                          t,
                        )}
                      </FieldError>
                    ) : null}
                  </Field>
                </FieldGroup>

                <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
                  {secondaryAction ? (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={(event) =>
                        handleSubmit(secondaryAction.onSubmit)(event)
                      }
                      disabled={busy}
                    >
                      {secondaryAction.label}
                    </Button>
                  ) : null}
                  <Button type="submit" disabled={submitDisabled || busy}>
                    {busy ? (
                      <LoaderCircle className="animate-spin" aria-hidden />
                    ) : null}
                    {submitLabel}
                  </Button>
                </div>
              </form>
            </CardContent>
          </Card>

          {items.length > 0 ? (
            <Card className="gap-4 lg:sticky lg:top-24">
              <CardHeader>
                <CardTitle>{t("checkout.summary.title")}</CardTitle>
              </CardHeader>
              <CardContent className="space-y-4">
                <ul className="divide-y">
                  {items.map((item) => (
                    <li
                      key={item.id}
                      className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0"
                    >
                      <div className="min-w-0">
                        <p className="font-medium">{item.product_name}</p>
                        <p className="text-sm text-muted-foreground">
                          {formatSpecs(
                            item.sku_specs,
                            t("checkout.summary.noSpecs"),
                          )}
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {t("checkout.summary.quantity", {
                            count: item.quantity,
                          })}
                        </p>
                      </div>
                      <p className="shrink-0 font-medium tabular-nums">
                        {formatPriceCents(item.line_total_cents)}
                      </p>
                    </li>
                  ))}
                </ul>
                <div className="flex items-center justify-between gap-4 border-t pt-4">
                  <span className="font-medium">
                    {t("checkout.summary.total")}
                  </span>
                  <span className="font-heading text-lg font-semibold tabular-nums">
                    {formatPriceCents(totalCents)}
                  </span>
                </div>
                <p className="text-xs leading-relaxed text-muted-foreground">
                  {summaryNotice}
                </p>
              </CardContent>
            </Card>
          ) : null}
        </div>
      )}
    </div>
  )
}

function savedAddressFormValues(
  address: CheckoutSavedAddress,
): CheckoutFormValues {
  return {
    receiver_name: address.receiver_name,
    receiver_phone: address.receiver_phone,
    shipping_address: address.shipping_address,
  }
}
