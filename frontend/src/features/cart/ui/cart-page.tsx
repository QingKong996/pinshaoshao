import { useMemo, useRef, useState } from "react"
import { ShoppingBag, Trash2 } from "lucide-react"
import type { TFunction } from "i18next"
import { useTranslation } from "react-i18next"
import { useNavigate } from "react-router"
import { Badge } from "@/shared/ui/badge"
import { Button } from "@/shared/ui/button"
import { Card } from "@/shared/ui/card"
import { ConfirmDialog } from "@/shared/ui/confirm-dialog"
import { Input } from "@/shared/ui/input"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { SignedOutState } from "@/shared/ui/signed-out-state"
import { Skeleton } from "@/shared/ui/skeleton"
import { formatPriceCents, formatSpecs } from "@/shared/lib/format"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import type { CartItem } from "../types"
import {
  cartSelectionSnapshot,
  summarizeSelection,
} from "../model/cart"
import { describeCartError } from "../model/errors"
import {
  useRemoveCartItem,
  useUpdateCartItemQuantity,
} from "../model/mutations"
import { useCart } from "../model/queries"

const EMPTY_CART: CartItem[] = []

export function CartPage() {
  const { t } = useTranslation("cart")
  useDocumentTitle(t("documentTitle"))
  const navigate = useNavigate()

  const cartQuery = useCart()
  const updateQuantity = useUpdateCartItemQuantity()
  const removeItem = useRemoveCartItem()
  const [selection, setSelection] = useState<Set<number> | null>(null)
  const [removeTarget, setRemoveTarget] = useState<CartItem | null>(null)
  const [actionError, setActionError] = useState<unknown>(null)
  const quantityUpdateInFlight = useRef(false)
  const isMutating = updateQuantity.isPending || removeItem.isPending

  const items = cartQuery.data ?? EMPTY_CART
  const availableIDs = useMemo(
    () =>
      items
        .filter((item) => item.availability === "available")
        .map((item) => item.id),
    [items],
  )
  const selectedIDs = useMemo(
    () => selection ?? new Set(availableIDs),
    [availableIDs, selection],
  )
  const summary = useMemo(
    () => summarizeSelection(items, selectedIDs),
    [items, selectedIDs],
  )

  function checkout() {
    if (quantityUpdateInFlight.current || isMutating || cartQuery.isError) {
      return
    }
    const selectedItems = items.filter(
      (item) => item.availability === "available" && selectedIDs.has(item.id),
    )
    const ids = selectedItems.map((item) => item.id).join(",")
    navigate(`/checkout?items=${ids}`, {
      state: { cartSelectionSnapshot: cartSelectionSnapshot(selectedItems) },
    })
  }

  function toggleItem(item: CartItem) {
    const next = new Set(selectedIDs)
    if (next.has(item.id)) {
      next.delete(item.id)
    } else {
      next.add(item.id)
    }
    setSelection(next)
  }

  async function changeQuantity(item: CartItem, quantity: number) {
    if (quantityUpdateInFlight.current || removeItem.isPending) {
      return false
    }
    if (quantity === item.quantity || quantity < 1) {
      return true
    }
    quantityUpdateInFlight.current = true
    setActionError(null)
    try {
      await updateQuantity.mutateAsync({ itemID: item.id, quantity })
      return true
    } catch (error) {
      setActionError(error)
      return false
    } finally {
      quantityUpdateInFlight.current = false
    }
  }

  async function confirmRemove() {
    if (!removeTarget) {
      return
    }
    setActionError(null)
    try {
      await removeItem.mutateAsync(removeTarget.id)
      setSelection((current) => {
        if (!current) {
          return current
        }
        const next = new Set(current)
        next.delete(removeTarget.id)
        return next
      })
      setRemoveTarget(null)
    } catch {
      return
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t("title")} description={t("description")} />

      {actionError ? (
        <QueryError
          title={t("errors.title")}
          description={describeCartError(actionError, t)}
          retryLabel={t("errors.dismiss")}
          onRetry={() => setActionError(null)}
        />
      ) : null}

      {cartQuery.error ? (
        <QueryError
          title={t("errors.loadTitle")}
          description={describeCartError(cartQuery.error, t)}
          retryLabel={t("errors.retry")}
          onRetry={cartQuery.refetch}
        />
      ) : null}

      {cartQuery.error && !cartQuery.data ? null : cartQuery.isPending ? (
        <CartSkeleton />
      ) : items.length === 0 ? (
        <Card className="items-center gap-3 px-6 py-14 text-center">
          <ShoppingBag
            className="size-10 text-muted-foreground"
            aria-hidden
          />
          <div className="space-y-1">
            <h2 className="font-heading text-lg font-medium">
              {t("empty.title")}
            </h2>
            <p className="text-muted-foreground">
              {t("empty.description")}
            </p>
          </div>
        </Card>
      ) : (
        <div className="grid items-start gap-6 lg:layout-content-summary">
          <Card className="gap-0 overflow-hidden p-0">
            <ul className="divide-y">
              {items.map((item) => (
                <CartItemRow
                  key={item.id}
                  item={item}
                  selected={selectedIDs.has(item.id)}
                  isPending={isMutating}
                  onToggle={() => toggleItem(item)}
                  onQuantityChange={(quantity) =>
                    changeQuantity(item, quantity)
                  }
                  onRemove={() => {
                    if (!quantityUpdateInFlight.current) {
                      removeItem.reset()
                      setRemoveTarget(item)
                    }
                  }}
                />
              ))}
            </ul>
          </Card>

          <Card
            role="region"
            aria-labelledby="cart-summary-title"
            className="gap-5 p-5 lg:sticky lg:top-24"
          >
            <h2
              id="cart-summary-title"
              className="font-heading text-base font-medium"
            >
              {t("summary.title")}
            </h2>
            <dl className="space-y-3 border-y py-4">
              <div className="flex items-center justify-between gap-4">
                <dt className="text-muted-foreground">
                  {t("summary.selected")}
                </dt>
                <dd>{t("summary.itemCount", { count: summary.count })}</dd>
              </div>
              <div className="flex items-center justify-between gap-4">
                <dt className="font-medium">{t("summary.subtotal")}</dt>
                <dd className="font-heading text-lg font-semibold tabular-nums">
                  {formatPriceCents(summary.subtotalCents)}
                </dd>
              </div>
            </dl>
            <p className="text-xs leading-relaxed text-muted-foreground">
              {t("summary.notice")}
            </p>
            <Button
              className="w-full"
              disabled={summary.count === 0 || isMutating || cartQuery.isError}
              onClick={checkout}
            >
              {t("summary.checkout")}
            </Button>
          </Card>
        </div>
      )}

      <ConfirmDialog
        open={removeTarget !== null}
        title={t("removeDialog.title")}
        description={t("removeDialog.description", {
          name: removeTarget?.product_name ?? "",
        })}
        cancelLabel={t("removeDialog.cancel")}
        confirmLabel={t("removeDialog.confirm")}
        confirmVariant="destructive"
        isPending={removeItem.isPending}
        errorMessage={removeItem.error ? describeCartError(removeItem.error, t) : null}
        onClose={() => {
          removeItem.reset()
          setRemoveTarget(null)
        }}
        onConfirm={() => void confirmRemove()}
      />
    </div>
  )
}

export function CartSignedOut() {
  const { t } = useTranslation("cart")

  return (
    <SignedOutState
      icon={ShoppingBag}
      documentTitle={t("documentTitle")}
      title={t("signedOut.title")}
      description={t("signedOut.description")}
      actionLabel={t("signedOut.action")}
    />
  )
}

function CartItemRow({
  item,
  selected,
  isPending,
  onToggle,
  onQuantityChange,
  onRemove,
}: {
  item: CartItem
  selected: boolean
  isPending: boolean
  onToggle: () => void
  onQuantityChange: (quantity: number) => Promise<boolean>
  onRemove: () => void
}) {
  const { t } = useTranslation("cart")
  const available = item.availability === "available"

  return (
    <li className="flex gap-3 p-4 sm:gap-4 sm:p-5">
      <input
        type="checkbox"
        checked={available && selected}
        disabled={!available}
        aria-label={t("item.select", { name: item.product_name })}
        onChange={onToggle}
        className="mt-1 size-4 shrink-0 accent-primary disabled:cursor-not-allowed"
      />

      <div className="flex min-w-0 flex-1 flex-col gap-4 sm:flex-row sm:justify-between">
        <div className="min-w-0 space-y-1.5">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-medium">{item.product_name}</h2>
            {available ? null : (
              <Badge variant="destructive">
                {availabilityLabel(item, t)}
              </Badge>
            )}
          </div>
          <p className="text-sm text-muted-foreground">
            {formatSpecs(item.sku_specs, t("item.defaultSpecs"))}
          </p>
          <p className="text-sm">
            {t("item.snapshotPrice", {
              price: formatPriceCents(item.unit_price_cents),
            })}
          </p>
        </div>

        <div className="flex shrink-0 flex-wrap items-end gap-4 sm:flex-col sm:items-end">
          <QuantityControl
            key={item.quantity}
            quantity={item.quantity}
            disabled={isPending}
            onChange={onQuantityChange}
          />
          <div className="text-right">
            <p className="text-xs text-muted-foreground">
              {t("item.lineTotal")}
            </p>
            <p className="font-medium tabular-nums">
              {formatPriceCents(item.line_total_cents)}
            </p>
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("item.remove", { name: item.product_name })}
            disabled={isPending}
            onClick={onRemove}
          >
            <Trash2 aria-hidden />
          </Button>
        </div>
      </div>
    </li>
  )
}

function QuantityControl({
  quantity,
  disabled,
  onChange,
}: {
  quantity: number
  disabled: boolean
  onChange: (quantity: number) => Promise<boolean>
}) {
  const { t } = useTranslation("cart")
  const [value, setValue] = useState(String(quantity))
  const cancelOnBlur = useRef(false)

  async function commit() {
    if (cancelOnBlur.current) {
      cancelOnBlur.current = false
      return
    }
    const next = Number(value)
    if (!Number.isInteger(next) || next < 1 || next > 2_147_483_647) {
      setValue(String(quantity))
      return
    }
    if (next !== quantity && !(await onChange(next))) {
      setValue(String(quantity))
    }
  }

  return (
    <div className="flex items-center gap-1">
      <Button
        variant="outline"
        size="icon-sm"
        aria-label={t("item.decrease")}
        disabled={disabled || quantity <= 1}
        onClick={() => void onChange(quantity - 1)}
      >
        −
      </Button>
      <Input
        value={value}
        inputMode="numeric"
        aria-label={t("item.quantity")}
        disabled={disabled}
        className="h-8 w-12 px-1 text-center tabular-nums"
        onChange={(event) => setValue(event.target.value)}
        onBlur={() => void commit()}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.currentTarget.blur()
          }
          if (event.key === "Escape") {
            cancelOnBlur.current = true
            setValue(String(quantity))
            event.currentTarget.blur()
          }
        }}
      />
      <Button
        variant="outline"
        size="icon-sm"
        aria-label={t("item.increase")}
        disabled={disabled || quantity >= 2_147_483_647}
        onClick={() => void onChange(quantity + 1)}
      >
        +
      </Button>
    </div>
  )
}

function availabilityLabel(
  item: CartItem,
  t: TFunction<"cart">,
) {
  switch (item.availability) {
    case "product_deleted":
      return t("availability.productDeleted")
    case "shop_banned":
      return t("availability.shopBanned")
    case "product_off_shelf":
      return t("availability.productOffShelf")
    case "sku_deleted":
      return t("availability.skuDeleted")
    case "sku_disabled":
      return t("availability.skuDisabled")
    case "out_of_stock":
      return t("availability.outOfStock")
    case "insufficient_stock":
      return t("availability.insufficientStock")
    default:
      return t("availability.available")
  }
}

function CartSkeleton() {
  return (
    <div className="grid gap-6 lg:layout-content-sidebar">
      <Card className="gap-0 divide-y overflow-hidden p-0">
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="flex gap-4 p-5">
            <Skeleton className="size-4" />
            <div className="flex-1 space-y-2">
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-3 w-56" />
              <Skeleton className="h-3 w-24" />
            </div>
          </div>
        ))}
      </Card>
      <Skeleton className="h-52 rounded-xl" />
    </div>
  )
}
