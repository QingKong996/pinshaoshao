import { Fragment, useEffect, useState } from "react"
import { LogOut } from "lucide-react"
import { useTranslation } from "react-i18next"
import {
  Link,
  Navigate,
  NavLink,
  Outlet,
  useMatches,
  useNavigate,
} from "react-router"
import { onUnauthorized } from "@/shared/api/client"
import { cn } from "cn"
import { useAdminAuth } from "@/features/admin"
import { BrandMark } from "@/shared/ui/brand-mark"
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/shared/ui/breadcrumb"
import { Button } from "@/shared/ui/button"
import { LanguageSwitcher } from "@/shared/ui/language-switcher"
import {
  Sidebar,
  SidebarContent,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from "@/shared/ui/sidebar"
import {
  ADMIN_CONSOLE_HOME_PATH,
  ADMIN_CONSOLE_NAV,
  ADMIN_CONSOLE_PATHS,
  type AdminConsoleBreadcrumb,
} from "../admin-navigation"

export type AdminConsoleRouteHandle = {
  breadcrumbs: AdminConsoleBreadcrumb[]
}

export function AdminConsoleLayout() {
  const { t } = useTranslation()
  const { session, signOut, expireSession } = useAdminAuth()
  const navigate = useNavigate()
  const [isSigningOut, setIsSigningOut] = useState(false)

  useEffect(() => {
    return onUnauthorized((token) => {
      if (expireSession(token)) {
        navigate(ADMIN_CONSOLE_PATHS.login, { replace: true })
      }
    })
  }, [expireSession, navigate])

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
    <SidebarProvider>
      <AdminConsoleSidebar />
      <SidebarInset>
        <header className="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b border-border/60 bg-background/80 px-4 backdrop-blur-xl md:px-6">
          <SidebarTrigger
            className="md:hidden"
            aria-label={t("admin:sidebarToggle")}
          />
          <AdminConsoleBreadcrumb className="min-w-0" />
          <div className="ml-auto flex items-center gap-1">
            <LanguageSwitcher className="hidden sm:inline-flex" />
            <span
              className="hidden max-w-40 truncate text-sm text-muted-foreground md:inline"
              title={t("admin:common.signedInAs", {
                username: session.username,
              })}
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
        </header>
        <div className="flex flex-1 flex-col gap-4 p-4 md:p-6">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  )
}

function AdminConsoleSidebar() {
  const { t } = useTranslation()

  return (
    <Sidebar
      collapsible="icon"
      mobileNavTitle={t("admin:title")}
      mobileNavDescription={t("admin:sidebarDescription")}
    >
      <SidebarHeader className="px-4 pt-4 group-data-[collapsible=icon]:px-2">
        <div className="flex items-center gap-1 group-data-[collapsible=icon]:justify-center">
          <BrandMark
            to={ADMIN_CONSOLE_HOME_PATH}
            className="group-data-[collapsible=icon]:hidden"
          />
          <SidebarTrigger className="ml-auto group-data-[collapsible=icon]:ml-0" />
        </div>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              {ADMIN_CONSOLE_NAV.map((item) => {
                const { icon: Icon, labelKey, to } = item
                const label = t(labelKey)

                return (
                  <SidebarMenuItem key={to}>
                    <SidebarMenuButton
                      tooltip={label}
                      className="h-9 group-has-[[aria-current=page]]/menu-item:bg-sidebar-accent group-has-[[aria-current=page]]/menu-item:font-medium group-has-[[aria-current=page]]/menu-item:text-sidebar-accent-foreground [&_svg]:size-4"
                      render={<NavLink to={to} />}
                    >
                      <Icon />
                      <span>{label}</span>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                )
              })}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarRail />
    </Sidebar>
  )
}

function AdminConsoleBreadcrumb({ className }: { className?: string }) {
  const { t } = useTranslation()
  const breadcrumbs = useMatches().flatMap(
    ({ handle }) =>
      (handle as AdminConsoleRouteHandle | undefined)?.breadcrumbs ?? [],
  )

  return (
    <Breadcrumb className={cn(className)}>
      <BreadcrumbList className="flex-nowrap overflow-hidden">
        <BreadcrumbItem className="hidden shrink-0 sm:inline-flex">
          <BreadcrumbLink
            className="truncate"
            render={<Link to={ADMIN_CONSOLE_HOME_PATH} />}
          >
            {t("admin:title")}
          </BreadcrumbLink>
        </BreadcrumbItem>
        {breadcrumbs.map((item, index) => (
          <Fragment key={item.labelKey}>
            <BreadcrumbSeparator
              className={cn("shrink-0", index === 0 && "hidden sm:block")}
            />
            <BreadcrumbItem className="min-w-0">
              {index === breadcrumbs.length - 1 || !item.to ? (
                <BreadcrumbPage className="truncate">
                  {t(item.labelKey)}
                </BreadcrumbPage>
              ) : (
                <BreadcrumbLink
                  className="truncate"
                  render={<Link to={item.to} />}
                >
                  {t(item.labelKey)}
                </BreadcrumbLink>
              )}
            </BreadcrumbItem>
          </Fragment>
        ))}
      </BreadcrumbList>
    </Breadcrumb>
  )
}
