import { Suspense, lazy } from "react"
import { clearSessionCache } from "../query-client"

const MockPaymentLayoutLazy = lazy(() =>
  import("@/mock/payment").then((module) => ({
    default: module.MockPaymentLayout,
  })),
)
export const MockPaymentProtected = lazy(() =>
  import("@/mock/payment").then((module) => ({
    default: module.MockPaymentProtected,
  })),
)
export const MockPaymentSignInPage = lazy(() =>
  import("@/mock/payment").then((module) => ({
    default: module.MockPaymentSignInPage,
  })),
)
export const MockPaymentPage = lazy(() =>
  import("@/mock/payment").then((module) => ({
    default: module.MockPaymentPage,
  })),
)
export const MockPaymentDetailPage = lazy(() =>
  import("@/mock/payment").then((module) => ({
    default: module.MockPaymentDetailPage,
  })),
)

const MockLogisticsLayoutLazy = lazy(() =>
  import("@/mock/logistics").then((module) => ({
    default: module.MockLogisticsLayout,
  })),
)
export const MockLogisticsProtected = lazy(() =>
  import("@/mock/logistics").then((module) => ({
    default: module.MockLogisticsProtected,
  })),
)
export const MockLogisticsSignInPage = lazy(() =>
  import("@/mock/logistics").then((module) => ({
    default: module.MockLogisticsSignInPage,
  })),
)
export const MockLogisticsPage = lazy(() =>
  import("@/mock/logistics").then((module) => ({
    default: module.MockLogisticsPage,
  })),
)
export const MockLogisticsDetailPage = lazy(() =>
  import("@/mock/logistics").then((module) => ({
    default: module.MockLogisticsDetailPage,
  })),
)

export function MockPaymentLayoutRoute() {
  return (
    <Suspense fallback={null}>
      <MockPaymentLayoutLazy onSessionChange={clearSessionCache} />
    </Suspense>
  )
}

export function MockLogisticsLayoutRoute() {
  return (
    <Suspense fallback={null}>
      <MockLogisticsLayoutLazy onSessionChange={clearSessionCache} />
    </Suspense>
  )
}
