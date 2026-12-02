import { useMemo, useState, type ComponentProps } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { Link, useLocation, useSearchParams } from "react-router"
import { useAuth } from "@/features/auth"
import { useAddresses } from "@/features/address"
import {
  cartQueryKeys,
  cartSelectionSnapshot,
  describeCartError,
  useCart,
} from "@/features/cart"
import {
  describeProductError,
  feedQueryKeys,
  isSKUPurchasable,
  useProductDetail,
} from "@/features/feed"
import {
  CheckoutPage,
  OrderSignedOut,
  cartCheckoutAttemptKey,
  directCheckoutAttemptKey,
  readCheckoutAttempt,
  type CheckoutLine,
} from "@/features/order"
import { buttonVariants } from "@/shared/ui/button-variants"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"

export function CheckoutRoute() {
  const { session } = useAuth()
  const [searchParams] = useSearchParams()

  if (!session) {
    return <OrderSignedOut />
  }

  const isDirect = ["product_id", "sku_id", "quantity"].some((key) =>
    searchParams.has(key),
  )

  if (isDirect) {
    return (
      <DirectCheckoutRoute
        username={session.username}
        searchParams={searchParams}
      />
    )
  }

  return (
    <CartCheckoutRoute
      username={session.username}
      searchParams={searchParams}
    />
  )
}

function DirectCheckoutRoute({
  username,
  searchParams,
}: {
  username: string
  searchParams: URLSearchParams
}) {
  const { t } = useTranslation("order")
  const { t: feedT } = useTranslation("feed")
  const queryClient = useQueryClient()

  const directProductID = positiveInteger(searchParams.get("product_id"))
  const directSKUID = positiveInteger(searchParams.get("sku_id"))
  const directQuantity = positiveInteger(searchParams.get("quantity") ?? "1")
  const validDirectLink =
    directProductID !== null &&
    directSKUID !== null &&
    directQuantity !== null

  const addressesQuery = useAddresses()
  const productQuery = useProductDetail(directProductID ?? 0, validDirectLink)

  if (
    !validDirectLink ||
    !directProductID ||
    !directSKUID ||
    !directQuantity
  ) {
    const backHref = directProductID ? `/products/${directProductID}` : "/"
    return (
      <QueryError
        title={t("checkout.direct.invalidTitle")}
        description={t("checkout.direct.invalidDescription")}
        action={
          <Link
            to={backHref}
            className={buttonVariants({ variant: "outline", size: "sm" })}
          >
            {directProductID
              ? t("checkout.backToProduct")
              : feedT("detail.back")}
          </Link>
        }
      />
    )
  }

  if (productQuery.isPending) {
    return <Skeleton className="h-96 rounded-xl" />
  }

  const product = productQuery.data
  const sku = product?.skus.find((candidate) => candidate.id === directSKUID)
  const attemptStorageKey = directCheckoutAttemptKey(
    username,
    directSKUID,
    directQuantity,
  )
  const hasPendingAttempt = readCheckoutAttempt(attemptStorageKey) !== null
  const canStartNew =
    !productQuery.error && sku !== undefined && isSKUPurchasable(sku)

  if (productQuery.error && !hasPendingAttempt) {
    return (
      <QueryError
        title={feedT("errors.productLoadTitle")}
        description={describeProductError(productQuery.error, feedT)}
        retryLabel={feedT("errors.retry")}
        onRetry={productQuery.refetch}
      />
    )
  }

  if (!canStartNew && !hasPendingAttempt) {
    return (
      <QueryError
        title={t("checkout.direct.unavailableTitle")}
        description={t("checkout.direct.unavailableDescription")}
        action={
          <Link
            to={`/products/${directProductID}`}
            className={buttonVariants({ variant: "outline", size: "sm" })}
          >
            {t("checkout.backToProduct")}
          </Link>
        }
      />
    )
  }

  if (addressesQuery.isPending) {
    return <Skeleton className="h-96 rounded-xl" />
  }

  const items: CheckoutLine[] =
    product && sku
      ? [
          {
            id: sku.id,
            product_name: product.name,
            sku_specs: sku.specs,
            unit_price_cents: sku.price_cents,
            quantity: directQuantity,
            line_total_cents: (BigInt(sku.price_cents) * BigInt(directQuantity)).toString(),
          },
        ]
      : []

  return (
    <CheckoutPage
      key={attemptStorageKey}
      items={items}
      savedAddresses={addressesQuery.data}
      mode={{
        type: "direct",
        skuID: directSKUID,
        quantity: directQuantity,
        attemptStorageKey,
        canStartNew,
      }}
      backHref={`/products/${directProductID}`}
      onOrderCreated={() => {
        void queryClient.invalidateQueries({
          queryKey: feedQueryKeys.feed(),
        })
      }}
    />
  )
}

function CartCheckoutRoute({
  username,
  searchParams,
}: {
  username: string
  searchParams: URLSearchParams
}) {
  const { t: cartT } = useTranslation("cart")
  const queryClient = useQueryClient()
  const location = useLocation()
  const cartSelectionBaseline = readCartSelectionSnapshot(location.state)

  const cartQuery = useCart()
  const addressesQuery = useAddresses()

  const selectedParam = searchParams.get("items")
  const selectedIDs = useMemo(() => {
    if (selectedParam === null) {
      return null
    }
    return new Set(
      selectedParam
        .split(",")
        .map((value) => Number(value))
        .filter((value) => Number.isInteger(value) && value > 0),
    )
  }, [selectedParam])

  if (cartQuery.error && !cartQuery.data) {
    return (
      <QueryError
        title={cartT("errors.loadTitle")}
        description={describeCartError(cartQuery.error, cartT)}
        retryLabel={cartT("errors.retry")}
        onRetry={cartQuery.refetch}
      />
    )
  }

  if (cartQuery.isPending || addressesQuery.isPending) {
    return <Skeleton className="h-96 rounded-xl" />
  }

  const cartItems = (cartQuery.data ?? []).filter(
    (item) =>
      item.availability === "available" &&
      (selectedIDs === null || selectedIDs.has(item.id)),
  )
  const cartAttemptStorageKey = cartCheckoutAttemptKey(username)
  const snapshot = cartSelectionSnapshot(cartItems)
  const initiallyChanged =
    (selectedIDs !== null && cartItems.length !== selectedIDs.size) ||
    (cartSelectionBaseline !== null && cartSelectionBaseline !== snapshot)

  return (
    <CartCheckoutReview
      key={`${location.key}:${cartAttemptStorageKey}`}
      items={cartItems}
      savedAddresses={addressesQuery.data}
      cartAttemptStorageKey={cartAttemptStorageKey}
      snapshot={snapshot}
      initiallyChanged={initiallyChanged}
      onCartConflict={async () => {
        await cartQuery.refetch()
      }}
      onOrderCreated={() => {
        void queryClient.invalidateQueries({
          queryKey: cartQueryKeys.cart(),
        })
        void queryClient.invalidateQueries({ queryKey: feedQueryKeys.feed() })
      }}
    />
  )
}

function CartCheckoutReview({
  snapshot,
  initiallyChanged,
  ...checkoutProps
}: ComponentProps<typeof CheckoutPage> & {
  snapshot: string
  initiallyChanged: boolean
}) {
  const [confirmedSnapshot, setConfirmedSnapshot] = useState<string | null>(
    () => (initiallyChanged ? null : snapshot),
  )

  return (
    <CheckoutPage
      {...checkoutProps}
      cartChangeNeedsConfirmation={confirmedSnapshot !== snapshot}
      onConfirmCartChanges={() => setConfirmedSnapshot(snapshot)}
    />
  )
}

function readCartSelectionSnapshot(state: unknown): string | null {
  if (state === null || typeof state !== "object") {
    return null
  }
  const value = (state as { cartSelectionSnapshot?: unknown })
    .cartSelectionSnapshot
  return typeof value === "string" ? value : null
}

function positiveInteger(value: string | null) {
  if (value === null) {
    return null
  }
  const parsed = Number(value)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null
}
