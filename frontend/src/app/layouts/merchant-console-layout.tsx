import { useTranslation } from "react-i18next"
import { Navigate } from "react-router"
import { UserMenu, useMerchantAuth } from "@/features/auth"
import {
  MERCHANT_CONSOLE_HOME_PATH,
  MERCHANT_CONSOLE_NAV,
  type MerchantConsoleBreadcrumb,
} from "../merchant-navigation"
import { ConsoleLayout } from "./console-layout"
import { useSessionExpiry } from "./use-session-expiry"

export type MerchantConsoleRouteHandle = {
  breadcrumbs: MerchantConsoleBreadcrumb[]
}

export function MerchantConsoleLayout() {
  const { t } = useTranslation()
  const { session, signOut, expireSession } = useMerchantAuth()
  useSessionExpiry(expireSession, "/merchant/signin")

  if (!session) {
    return <Navigate to="/merchant/signin" replace />
  }

  return (
    <ConsoleLayout
      title={t("console:title")}
      homePath={MERCHANT_CONSOLE_HOME_PATH}
      navigation={MERCHANT_CONSOLE_NAV}
      sidebarDescription={t("console:sidebarDescription")}
      sidebarToggleLabel={t("console:sidebarToggle")}
      accountMenu={
        <div className="ml-auto">
          <UserMenu session={session} signOut={signOut} menuAlign="end" />
        </div>
      }
    />
  )
}
