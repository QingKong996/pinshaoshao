import { ArrowLeft } from "lucide-react"
import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { Link } from "react-router"
import { useDocumentTitle } from "@/shared/hooks/use-document-title"
import {
  formatDateTimeSeconds,
  formatPriceCents,
  formatSpecs,
} from "@/shared/lib/format"
import { buttonVariants } from "@/shared/ui/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/shared/ui/card"
import { PageHeader } from "@/shared/ui/page-header"
import { QueryError } from "@/shared/ui/query-error"
import { Skeleton } from "@/shared/ui/skeleton"
import {
  MERCHANT_ORDER_NOT_FOUND_ERROR,
  describeMerchantOrderError,
} from "../model/errors"
import {
  useMerchantOrder,
  useMerchantOrderReceiver,
} from "../model/queries"
import type { MerchantOrderDetail, MerchantOrderItem } from "../types"
import { MerchantOrderStatusBadge } from "./order-status-badge"

export default function MerchantOrderDetailPage({
  subOrderID,
  backHref,
  renderActions,
}: {
  subOrderID: number
  backHref: string
  renderActions?: (order: MerchantOrderDetail) => ReactNode
}) {
  const { t } = useTranslation("console")
  const validSubOrderID = Number.isInteger(subOrderID) && subOrderID > 0
  const orderQuery = useMerchantOrder(subOrderID)
  const receiverVisible = orderQuery.data
    ? canViewReceiver(orderQuery.data.status)
    : false
  const receiverQuery = useMerchantOrderReceiver(subOrderID, receiverVisible)

  useDocumentTitle(
    orderQuery.data
      ? t("documentTitle.orderDetail", { id: orderQuery.data.id })
      : t("documentTitle.orders"),
  )

  if (!validSubOrderID) {
    return (
      <div className="flex flex-col gap-6">
        <BackLink backHref={backHref} />
        <QueryError
          title={t("common.loadError")}
          description={describeMerchantOrderError(
            MERCHANT_ORDER_NOT_FOUND_ERROR,
            t,
          )}
        />
      </div>
    )
  }

  if (orderQuery.error && !orderQuery.data) {
    return (
      <div className="flex flex-col gap-6">
        <BackLink backHref={backHref} />
        <QueryError
          title={t("common.loadError")}
          description={describeMerchantOrderError(orderQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={orderQuery.refetch}
        />
      </div>
    )
  }

  if (orderQuery.isPending) {
    return <MerchantOrderDetailSkeleton />
  }

  if (!orderQuery.data) {
    return null
  }

  const order = orderQuery.data

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-2">
            {t("orders.detail.title", { id: order.id })}
            <MerchantOrderStatusBadge status={order.status} />
          </span>
        }
        description={t("orders.detail.description", {
          orderID: order.order_id,
          date: formatDateTimeSeconds(order.created_at),
        })}
        actions={
          <>
            <Link
              to={backHref}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <ArrowLeft aria-hidden />
              {t("orders.detail.back")}
            </Link>
            {renderActions?.(order)}
          </>
        }
      />

      {orderQuery.error ? (
        <QueryError
          title={t("common.loadError")}
          description={describeMerchantOrderError(orderQuery.error, t)}
          retryLabel={t("common.retry")}
          onRetry={orderQuery.refetch}
        />
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle>{t("orders.detail.summary.title")}</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <SummaryItem
            label={t("orders.detail.summary.total")}
            value={formatPriceCents(order.total_amount_cents)}
          />
          <SummaryItem
            label={t("orders.detail.summary.items")}
            value={String(order.item_count)}
          />
          <SummaryItem
            label={t("orders.detail.summary.paidAt")}
            value={
              order.paid_at
                ? formatDateTimeSeconds(order.paid_at)
                : t("orders.detail.notPaid")
            }
          />
          <SummaryItem
            label={t("orders.detail.summary.createdAt")}
            value={formatDateTimeSeconds(order.created_at)}
          />
        </CardContent>
      </Card>

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <Card>
          <CardHeader>
            <CardTitle>{t("orders.detail.items.title")}</CardTitle>
          </CardHeader>
          <CardContent>
            {order.items.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t("orders.detail.items.empty")}
              </p>
            ) : (
              <ul className="divide-y">
                {order.items.map((item) => (
                  <OrderItemRow key={item.id} item={item} />
                ))}
              </ul>
            )}
          </CardContent>
        </Card>

        <div className="grid gap-4">
          {receiverVisible ? (
            <Card>
              <CardHeader>
                <CardTitle>{t("orders.detail.receiver.title")}</CardTitle>
              </CardHeader>
              <CardContent className="space-y-3 text-sm">
                {receiverQuery.error ? (
                  <QueryError
                    title={t("common.loadError")}
                    description={describeMerchantOrderError(
                      receiverQuery.error,
                      t,
                    )}
                    retryLabel={t("common.retry")}
                    onRetry={receiverQuery.refetch}
                  />
                ) : receiverQuery.isPending || !receiverQuery.data ? (
                  <div className="space-y-3">
                    <Skeleton className="h-4 w-24" />
                    <Skeleton className="h-4 w-32" />
                    <Skeleton className="h-10 w-full" />
                  </div>
                ) : (
                  <>
                    <DetailItem
                      label={t("orders.detail.receiver.name")}
                      value={receiverQuery.data.receiver_name}
                    />
                    <DetailItem
                      label={t("orders.detail.receiver.phone")}
                      value={receiverQuery.data.receiver_phone}
                    />
                    <DetailItem
                      label={t("orders.detail.receiver.address")}
                      value={receiverQuery.data.shipping_address}
                    />
                  </>
                )}
              </CardContent>
            </Card>
          ) : null}

          <Card>
            <CardHeader>
              <CardTitle>{t("orders.detail.meta.title")}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3 text-sm">
              <DetailItem
                label={t("orders.detail.meta.order")}
                value={`#${order.order_id}`}
              />
              <DetailItem
                label={t("orders.detail.meta.subOrder")}
                value={`#${order.id}`}
              />
              <DetailItem
                label={t("orders.detail.meta.updatedAt")}
                value={formatDateTimeSeconds(order.updated_at)}
              />
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  )
}

function canViewReceiver(status: MerchantOrderDetail["status"]) {
  return (
    status === "awaiting_shipment" ||
    status === "shipped" ||
    status === "completed"
  )
}

function BackLink({ backHref }: { backHref: string }) {
  const { t } = useTranslation("console")

  return (
    <Link
      to={backHref}
      className="inline-flex w-fit items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
    >
      <ArrowLeft className="size-4" aria-hidden />
      {t("orders.detail.back")}
    </Link>
  )
}

function OrderItemRow({ item }: { item: MerchantOrderItem }) {
  const { t } = useTranslation("console")

  return (
    <li className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="font-medium">{item.product_name}</p>
        <p className="text-sm text-muted-foreground">
          {formatSpecs(item.sku_specs, t("orders.detail.items.noSpecs"))}
        </p>
        <p className="text-sm text-muted-foreground">
          {t("orders.detail.items.quantity", {
            price: formatPriceCents(item.unit_price_cents),
            quantity: item.quantity,
          })}
        </p>
      </div>
      <p className="shrink-0 font-medium tabular-nums">
        {formatPriceCents(item.line_amount_cents)}
      </p>
    </li>
  )
}

function SummaryItem({ label, value }: { label: string; value: string }) {
  return (
    <div className="space-y-1">
      <p className="text-sm text-muted-foreground">{label}</p>
      <p className="font-medium tabular-nums">{value}</p>
    </div>
  )
}

function DetailItem({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-muted-foreground">{label}</p>
      <p className="font-medium break-words">{value}</p>
    </div>
  )
}

function MerchantOrderDetailSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-16 w-80" />
      <Skeleton className="h-32 rounded-xl" />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <Skeleton className="h-72 rounded-xl" />
        <div className="grid gap-4">
          <Skeleton className="h-48 rounded-xl" />
          <Skeleton className="h-40 rounded-xl" />
        </div>
      </div>
    </div>
  )
}
