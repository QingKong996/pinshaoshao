import { useTranslation } from "react-i18next"
import { useParams } from "react-router"
import { MockDetailPage } from "@/mock/shared/mock-detail-page"
import { Skeleton } from "@/shared/ui/skeleton"
import { describeShipmentError } from "../model/errors"
import { MOCK_LOGISTICS_ROUTE_PATHS } from "../model/paths"
import { useMockShipment } from "../model/queries"
import { ShipmentDetail } from "./shipment-detail"

export function MockLogisticsDetailPage() {
  const { shipmentNo = "" } = useParams()
  const { t } = useTranslation("mocklogistics")
  const shipment = useMockShipment(shipmentNo)

  return (
    <MockDetailPage
      id={shipmentNo}
      documentTitle={t("documentTitle.detail", {
        shipmentNo: shipment.data?.shipment_no ?? shipmentNo,
      })}
      backPath={MOCK_LOGISTICS_ROUTE_PATHS.list}
      backLabel={t("actions.back")}
      notFoundTitle={t("errors.notFound")}
      invalidDescription={t("errors.invalidShipment")}
      loadErrorTitle={t("errors.loadTitle")}
      retryLabel={t("actions.retry")}
      query={shipment}
      describeError={(error) => describeShipmentError(error, t)}
      skeleton={<DetailSkeleton />}
      renderDetail={(data, isRefreshing, onRefresh) => (
        <ShipmentDetail
          shipment={data}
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
      <Skeleton className="h-44 rounded-xl" />
      <div className="grid gap-6 lg:grid-cols-2">
        <Skeleton className="h-72 rounded-xl" />
        <Skeleton className="h-72 rounded-xl" />
      </div>
      <Skeleton className="h-96 rounded-xl" />
      <Skeleton className="h-56 rounded-xl" />
    </div>
  )
}
