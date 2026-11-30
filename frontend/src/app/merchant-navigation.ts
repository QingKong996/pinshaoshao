import {
  ClipboardList,
  LayoutDashboard,
  Package,
  Truck,
  type LucideIcon,
} from "lucide-react"

export const MERCHANT_CONSOLE_BASE_PATH = "/merchant"

export const MERCHANT_CONSOLE_PATHS = {
  dashboard: "/merchant/dashboard",
  orders: "/merchant/orders",
  logistics: "/merchant/logistics",
  products: "/merchant/products",
  categories: "/merchant/categories",
  inventory: "/merchant/inventory",
} as const

export const MERCHANT_CONSOLE_HOME_PATH = MERCHANT_CONSOLE_PATHS.dashboard

type MerchantConsoleNavKey =
  | keyof typeof MERCHANT_CONSOLE_PATHS
  | "orderDetail"
  | "productInfo"
  | "shipmentDetail"

export type MerchantConsoleNavLabelKey = `console:nav.${MerchantConsoleNavKey}`

export type MerchantConsoleNavLink = {
  to: string
  labelKey: MerchantConsoleNavLabelKey
}

export type MerchantConsoleBreadcrumb = {
  to?: string
  labelKey: MerchantConsoleNavLabelKey
}

export type MerchantConsoleNavItem = {
  icon: LucideIcon
  labelKey: MerchantConsoleNavLabelKey
} & (
  | {
      to: string
      children?: never
    }
  | {
      to?: never
      children: MerchantConsoleNavLink[]
    }
)

export const MERCHANT_CONSOLE_NAV: MerchantConsoleNavItem[] = [
  {
    to: MERCHANT_CONSOLE_PATHS.dashboard,
    icon: LayoutDashboard,
    labelKey: "console:nav.dashboard",
  },
  {
    to: MERCHANT_CONSOLE_PATHS.orders,
    icon: ClipboardList,
    labelKey: "console:nav.orders",
  },
  {
    to: MERCHANT_CONSOLE_PATHS.logistics,
    icon: Truck,
    labelKey: "console:nav.logistics",
  },
  {
    icon: Package,
    labelKey: "console:nav.products",
    children: [
      {
        to: MERCHANT_CONSOLE_PATHS.products,
        labelKey: "console:nav.productInfo",
      },
      { to: MERCHANT_CONSOLE_PATHS.categories, labelKey: "console:nav.categories" },
      { to: MERCHANT_CONSOLE_PATHS.inventory, labelKey: "console:nav.inventory" },
    ],
  },
]

export function merchantConsoleProductPath(productID: number) {
  return `${MERCHANT_CONSOLE_PATHS.products}/${productID}`
}
