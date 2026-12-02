import type { ReactNode } from "react"
import { Outlet } from "react-router"
import { useAuth } from "@/features/auth"
import { SiteFooter } from "./site-footer"
import { SiteHeader } from "./site-header"
import { useSessionExpiry } from "./use-session-expiry"

export function BuyerSessionLayout() {
  const { expireSession } = useAuth()
  useSessionExpiry(expireSession, "/signin")

  return (
    <div className="flex min-h-svh flex-col">
      <SiteHeader />
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 sm:px-6">
        <Outlet />
      </main>
      <SiteFooter />
    </div>
  )
}

export function RequireBuyerSession({
  fallback,
  children,
}: {
  fallback: ReactNode
  children: ReactNode
}) {
  const { session } = useAuth()
  return session ? children : fallback
}
