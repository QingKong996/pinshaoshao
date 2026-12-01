import { createBrowserRouter, Navigate } from "react-router"
import {
  AdminLoginPage,
  AdminShopDetailPage,
  AdminShopsPage,
  AdminUsersPage,
} from "@/features/admin"
import { AddressBookPage, AddressSignedOut } from "@/features/address"
import {
  MerchantSignInPage,
  MerchantSignUpPage,
  SignInPage,
  SignUpPage,
} from "@/features/auth"
import { CartPage, CartSignedOut } from "@/features/cart"
import { MerchantShipmentsPage } from "@/features/logistics"
import { MerchantDashboardPage } from "@/features/merchant-dashboard"
import { OrderListPage, OrderSignedOut } from "@/features/order"
import {
  ADMIN_CONSOLE_BASE_PATH,
  ADMIN_CONSOLE_HOME_PATH,
  ADMIN_CONSOLE_PATHS,
} from "./admin-navigation"
import {
  AdminConsoleLayout,
  type AdminConsoleRouteHandle,
} from "./layouts/admin-console-layout"
import {
  BuyerSessionLayout,
  RequireBuyerSession,
} from "./layouts/buyer-session-layout"
import {
  MerchantConsoleLayout,
  type MerchantConsoleRouteHandle,
} from "./layouts/merchant-console-layout"
import { RootLayout } from "./layouts/root-layout"
import {
  MERCHANT_CONSOLE_BASE_PATH,
  MERCHANT_CONSOLE_HOME_PATH,
  MERCHANT_CONSOLE_PATHS,
} from "./merchant-navigation"
import HomePage from "./pages/home"
import MerchantHomePage from "./pages/merchant-home/merchant-home-page"
import NotFoundPage from "./pages/not-found"
import { CheckoutRoute } from "./routes/checkout-route"
import { MerchantCategoriesRoute } from "./routes/merchant-categories-route"
import { MerchantInventoryRoute } from "./routes/merchant-inventory-route"
import { MerchantOrderDetailRoute } from "./routes/merchant-order-detail-route"
import { MerchantOrdersRoute } from "./routes/merchant-orders-route"
import { MerchantProductDetailRoute } from "./routes/merchant-product-detail-route"
import { MerchantProductsRoute } from "./routes/merchant-products-route"
import { MerchantShipmentDetailRoute } from "./routes/merchant-shipment-detail-route"
import {
  MockLogisticsDetailPage,
  MockLogisticsLayoutRoute,
  MockLogisticsPage,
  MockLogisticsProtected,
  MockLogisticsSignInPage,
  MockPaymentDetailPage,
  MockPaymentLayoutRoute,
  MockPaymentPage,
  MockPaymentProtected,
  MockPaymentSignInPage,
} from "./routes/mock-routes"
import { OrderDetailRoute } from "./routes/order-detail-route"
import { ProductDetailRoute } from "./routes/product-detail-route"
import { ShipmentDetailRoute } from "./routes/shipment-detail-route"

export const router = createBrowserRouter([
  {
    element: <RootLayout />,
    children: [
      { path: "/signin", element: <SignInPage /> },
      { path: "/signup", element: <SignUpPage /> },
      {
        element: <BuyerSessionLayout />,
        children: [
          { path: "/", element: <HomePage /> },
          {
            path: "/cart",
            element: (
              <RequireBuyerSession fallback={<CartSignedOut />}>
                <CartPage />
              </RequireBuyerSession>
            ),
          },
          {
            path: "/addresses",
            element: (
              <RequireBuyerSession fallback={<AddressSignedOut />}>
                <AddressBookPage />
              </RequireBuyerSession>
            ),
          },
          { path: "/checkout", element: <CheckoutRoute /> },
          { path: "/products/:productID", element: <ProductDetailRoute /> },
          {
            path: "/orders",
            element: (
              <RequireBuyerSession fallback={<OrderSignedOut />}>
                <OrderListPage />
              </RequireBuyerSession>
            ),
          },
          { path: "/orders/:orderID", element: <OrderDetailRoute /> },
          { path: "/shipments/:shipmentNo", element: <ShipmentDetailRoute /> },
        ],
      },
      {
        path: "/mockpay",
        element: <MockPaymentLayoutRoute />,
        children: [
          { path: "signin", element: <MockPaymentSignInPage /> },
          {
            element: <MockPaymentProtected />,
            children: [
              { index: true, element: <MockPaymentPage /> },
              {
                path: "payments/:paymentNo",
                element: <MockPaymentDetailPage />,
              },
            ],
          },
        ],
      },
      {
        path: "/mocklogistics",
        element: <MockLogisticsLayoutRoute />,
        children: [
          { path: "signin", element: <MockLogisticsSignInPage /> },
          {
            element: <MockLogisticsProtected />,
            children: [
              { index: true, element: <MockLogisticsPage /> },
              {
                path: "shipments/:shipmentNo",
                element: <MockLogisticsDetailPage />,
              },
            ],
          },
        ],
      },
      {
        path: "/merchant/signin",
        element: <MerchantSignInPage redirectTo={MERCHANT_CONSOLE_HOME_PATH} />,
      },
      {
        path: "/merchant/signup",
        element: <MerchantSignUpPage redirectTo={MERCHANT_CONSOLE_HOME_PATH} />,
      },
      {
        path: ADMIN_CONSOLE_PATHS.login,
        element: <AdminLoginPage />,
      },
      {
        path: ADMIN_CONSOLE_BASE_PATH,
        element: <AdminConsoleLayout />,
        children: [
          {
            index: true,
            element: <Navigate to={ADMIN_CONSOLE_HOME_PATH} replace />,
          },
          {
            path: "users",
            element: <AdminUsersPage />,
            handle: {
              breadcrumbs: [
                {
                  to: ADMIN_CONSOLE_PATHS.users,
                  labelKey: "admin:nav.users",
                },
              ],
            } satisfies AdminConsoleRouteHandle,
          },
          {
            path: "shops",
            element: <AdminShopsPage />,
            handle: {
              breadcrumbs: [
                {
                  to: ADMIN_CONSOLE_PATHS.shops,
                  labelKey: "admin:nav.shops",
                },
              ],
            } satisfies AdminConsoleRouteHandle,
          },
          {
            path: "shops/:shopID",
            element: <AdminShopDetailPage />,
            handle: {
              breadcrumbs: [
                {
                  to: ADMIN_CONSOLE_PATHS.shops,
                  labelKey: "admin:nav.shops",
                },
                {
                  labelKey: "admin:nav.shopDetail",
                },
              ],
            } satisfies AdminConsoleRouteHandle,
          },
        ],
      },
      {
        path: MERCHANT_CONSOLE_BASE_PATH,
        element: <MerchantHomePage />,
      },
      {
        element: <MerchantConsoleLayout />,
        children: [
          {
            path: MERCHANT_CONSOLE_PATHS.dashboard,
            element: <MerchantDashboardPage />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.dashboard,
                  labelKey: "console:nav.dashboard",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: MERCHANT_CONSOLE_PATHS.orders,
            element: <MerchantOrdersRoute />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.orders,
                  labelKey: "console:nav.orders",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: `${MERCHANT_CONSOLE_PATHS.orders}/:subOrderID`,
            element: <MerchantOrderDetailRoute />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.orders,
                  labelKey: "console:nav.orders",
                },
                {
                  labelKey: "console:nav.orderDetail",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: MERCHANT_CONSOLE_PATHS.logistics,
            element: <MerchantShipmentsPage />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.logistics,
                  labelKey: "console:nav.logistics",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: `${MERCHANT_CONSOLE_PATHS.logistics}/:shipmentNo`,
            element: <MerchantShipmentDetailRoute />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.logistics,
                  labelKey: "console:nav.logistics",
                },
                {
                  labelKey: "console:nav.shipmentDetail",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: MERCHANT_CONSOLE_PATHS.products,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.products,
                  labelKey: "console:nav.productInfo",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
            children: [
              { index: true, element: <MerchantProductsRoute /> },
              { path: ":productID", element: <MerchantProductDetailRoute /> },
            ],
          },
          {
            path: MERCHANT_CONSOLE_PATHS.categories,
            element: <MerchantCategoriesRoute />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.products,
                  labelKey: "console:nav.products",
                },
                {
                  to: MERCHANT_CONSOLE_PATHS.categories,
                  labelKey: "console:nav.categories",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
          {
            path: MERCHANT_CONSOLE_PATHS.inventory,
            element: <MerchantInventoryRoute />,
            handle: {
              breadcrumbs: [
                {
                  to: MERCHANT_CONSOLE_PATHS.products,
                  labelKey: "console:nav.products",
                },
                {
                  to: MERCHANT_CONSOLE_PATHS.inventory,
                  labelKey: "console:nav.inventory",
                },
              ],
            } satisfies MerchantConsoleRouteHandle,
          },
        ],
      },
      { path: "*", element: <NotFoundPage /> },
    ],
  },
])
