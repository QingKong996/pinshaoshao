import { useState } from "react"
import { LogOut } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Navigate, useNavigate } from "react-router"
import { useAdminAuth } from "@/features/admin"
import { Button } from "@/shared/ui/button"
import { LanguageSwitcher } from "@/shared/ui/language-switcher"
import {
  ADMIN_CONSOLE_HOME_PATH,
  ADMIN_CONSOLE_NAV,
  ADMIN_CONSOLE_PATHS,
  type AdminConsoleBreadcrumb,
} from "../admin-navigation"
import { ConsoleLayout } from "./console-layout"
import { useSessionExpiry } from "./use-session-expiry"

export type AdminConsoleRouteHandle = {
  breadcrumbs: AdminConsoleBreadcrumb[]
}

export function AdminConsoleLayout() {
  const { t } = useTranslation()
  const { session, signOut, expireSession } = useAdminAuth()
  const navigate = useNavigate()
  const [isSigningOut, setIsSigningOut] = useState(false)
  useSessionExpiry(expireSession, ADMIN_CONSOLE_PATHS.login)

  if (!session) {
    return <Navigate to={ADMIN_CONSOLE_PATHS.login} replace />
  }

  async function handleSignOut() {
    setIsSigningOut(true)
    await signOut()
    navigate(ADMIN_CONSOLE_PATHS.login, { replace: true })
    setIsSigningOut(false)
  }

  return (
    <ConsoleLayout
      title={t("admin:title")}
      homePath={ADMIN_CONSOLE_HOME_PATH}
      brandPath={ADMIN_CONSOLE_HOME_PATH}
      navigation={ADMIN_CONSOLE_NAV}
      sidebarDescription={t("admin:sidebarDescription")}
      sidebarToggleLabel={t("admin:sidebarToggle")}
      accountMenu={
        <div className="ml-auto flex items-center gap-1">
          <LanguageSwitcher className="hidden sm:inline-flex" />
          <span
            className="hidden max-w-40 truncate text-sm text-muted-foreground md:inline"
            title={t("admin:common.signedInAs", { username: session.username })}
          >
            {session.username}
          </span>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("admin:common.signOut")}
            disabled={isSigningOut}
            onClick={() => void handleSignOut()}
          >
            <LogOut aria-hidden />
          </Button>
        </div>
      }
    />
  )
}
