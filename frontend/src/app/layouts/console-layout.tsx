import { Fragment, type ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { Link, NavLink, Outlet, useMatches } from "react-router"
import { cn } from "cn"
import { BrandMark } from "@/shared/ui/brand-mark"
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/shared/ui/breadcrumb"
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
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from "@/shared/ui/sidebar"
import type { AdminConsoleBreadcrumb, AdminConsoleNavItem } from "../admin-navigation"
import type { MerchantConsoleBreadcrumb, MerchantConsoleNavItem } from "../merchant-navigation"

type RouteHandle = { breadcrumbs: (AdminConsoleBreadcrumb | MerchantConsoleBreadcrumb)[] }

export function ConsoleLayout({
  title,
  homePath,
  brandPath,
  navigation,
  sidebarDescription,
  sidebarToggleLabel,
  accountMenu,
}: {
  title: string
  homePath: string
  brandPath?: string
  navigation: (AdminConsoleNavItem | MerchantConsoleNavItem)[]
  sidebarDescription: string
  sidebarToggleLabel: string
  accountMenu: ReactNode
}) {
  const { t } = useTranslation()

  return (
    <SidebarProvider>
      <Sidebar mobileNavTitle={title} mobileNavDescription={sidebarDescription}>
        <SidebarHeader className="px-4 pt-4 group-data-[collapsible=icon]:px-2">
          <div className="flex items-center gap-1 group-data-[collapsible=icon]:justify-center">
            <BrandMark to={brandPath} className="group-data-[collapsible=icon]:hidden" />
            <SidebarTrigger className="ml-auto group-data-[collapsible=icon]:ml-0" />
          </div>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <SidebarMenu>
                {navigation.map((item) => {
                  const { icon: Icon, labelKey, to } = item
                  const children = "children" in item ? item.children : undefined
                  const label = t(labelKey)

                  return (
                    <SidebarMenuItem key={to ?? labelKey}>
                      <SidebarMenuButton
                        tooltip={label}
                        className={cn(
                          "h-9 group-has-[[aria-current=page]]/menu-item:bg-sidebar-accent group-has-[[aria-current=page]]/menu-item:font-medium group-has-[[aria-current=page]]/menu-item:text-sidebar-accent-foreground [&_svg]:size-4",
                          children && "cursor-default font-medium hover:bg-transparent hover:text-sidebar-foreground",
                        )}
                        render={to === undefined ? <div /> : <NavLink to={to} />}
                      >
                        <Icon />
                        <span>{label}</span>
                      </SidebarMenuButton>
                      {children && (
                        <SidebarMenuSub>
                          {children.map((child) => (
                            <SidebarMenuSubItem key={child.to}>
                              <SidebarMenuSubButton
                                className="h-8 aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground"
                                render={<NavLink to={child.to} />}
                              >
                                <span>{t(child.labelKey)}</span>
                              </SidebarMenuSubButton>
                            </SidebarMenuSubItem>
                          ))}
                        </SidebarMenuSub>
                      )}
                    </SidebarMenuItem>
                  )
                })}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
        <SidebarRail />
      </Sidebar>
      <SidebarInset>
        <header className="sticky top-0 z-10 flex h-14 shrink-0 items-center gap-2 border-b border-border/60 bg-background/80 px-4 backdrop-blur-xl md:px-6">
          <SidebarTrigger className="md:hidden" aria-label={sidebarToggleLabel} />
          <ConsoleBreadcrumb title={title} homePath={homePath} />
          {accountMenu}
        </header>
        <div className="flex flex-1 flex-col gap-4 p-4 md:p-6">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  )
}

function ConsoleBreadcrumb({ title, homePath }: { title: string; homePath: string }) {
  const { t } = useTranslation()
  const breadcrumbs = useMatches().flatMap(
    ({ handle }) => (handle as RouteHandle | undefined)?.breadcrumbs ?? [],
  )

  return (
    <Breadcrumb className="min-w-0">
      <BreadcrumbList className="flex-nowrap overflow-hidden">
        <BreadcrumbItem className="hidden shrink-0 sm:inline-flex">
          <BreadcrumbLink className="truncate" render={<Link to={homePath} />}>
            {title}
          </BreadcrumbLink>
        </BreadcrumbItem>
        {breadcrumbs.map((item, index) => (
          <Fragment key={item.labelKey}>
            <BreadcrumbSeparator
              className={cn("shrink-0", index === 0 && "hidden sm:block")}
            />
            <BreadcrumbItem className="min-w-0">
              {index === breadcrumbs.length - 1 || !item.to ? (
                <BreadcrumbPage className="truncate">{t(item.labelKey)}</BreadcrumbPage>
              ) : (
                <BreadcrumbLink className="truncate" render={<Link to={item.to} />}>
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
