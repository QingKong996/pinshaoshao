import { useTranslation } from "react-i18next"
import { useParams } from "react-router"
import { MockDetailPage } from "@/mock/shared/mock-detail-page"
import { Skeleton } from "@/shared/ui/skeleton"
import { describePaymentError } from "../model/errors"
import { MOCK_PAYMENT_ROUTE_PATHS } from "../model/paths"
import { useMockPayment } from "../model/queries"
import { PaymentDetail } from "./payment-detail"

export function MockPaymentDetailPage() {
  const { paymentNo = "" } = useParams()
  const { t } = useTranslation("mockpayment")
  const payment = useMockPayment(paymentNo)

  return (
    <MockDetailPage
      id={paymentNo}
      documentTitle={t("documentTitle.detail", {
        paymentNo: payment.data?.payment_no ?? paymentNo,
      })}
      backPath={MOCK_PAYMENT_ROUTE_PATHS.list}
      backLabel={t("actions.back")}
      notFoundTitle={t("errors.notFound")}
      invalidDescription={t("errors.invalidPayment")}
      loadErrorTitle={t("errors.loadTitle")}
      retryLabel={t("actions.retry")}
      query={payment}
      describeError={(error) => describePaymentError(error, t)}
      skeleton={<DetailSkeleton />}
      renderDetail={(data, isRefreshing, onRefresh) => (
        <PaymentDetail
          payment={data}
          isRefreshing={isRefreshing}
          onRefresh={onRefresh}
        />
      )}
    />
  )
}

function DetailSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-16 w-72" />
      <Skeleton className="h-40 rounded-xl" />
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <Skeleton className="h-80 rounded-xl" />
        <Skeleton className="h-52 rounded-xl" />
      </div>
      <Skeleton className="h-56 rounded-xl" />
    </div>
  )
}
