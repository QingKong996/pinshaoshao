import { Store, Users, type LucideIcon } from "lucide-react"

export const ADMIN_CONSOLE_BASE_PATH = "/admin"

export const ADMIN_CONSOLE_PATHS = {
  login: "/admin/login",
  users: "/admin/users",
  shops: "/admin/shops",
} as const

export const ADMIN_CONSOLE_HOME_PATH = ADMIN_CONSOLE_PATHS.users

type AdminConsoleNavKey = "users" | "shops" | "shopDetail"

export type AdminConsoleNavLabelKey = `admin:nav.${AdminConsoleNavKey}`

export type AdminConsoleBreadcrumb = {
  to?: string
  labelKey: AdminConsoleNavLabelKey
}

export type AdminConsoleNavItem = {
  to: string
  icon: LucideIcon
  labelKey: AdminConsoleNavLabelKey
}

export const ADMIN_CONSOLE_NAV: AdminConsoleNavItem[] = [
  {
    to: ADMIN_CONSOLE_PATHS.users,
    icon: Users,
    labelKey: "admin:nav.users",
  },
  {
    to: ADMIN_CONSOLE_PATHS.shops,
    icon: Store,
    labelKey: "admin:nav.shops",
  },
]
