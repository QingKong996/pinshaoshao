import { useEffect, type ReactNode } from "react"
import { Outlet, useNavigate } from "react-router"
import { useAuth } from "@/features/auth"
import { onUnauthorized } from "@/shared/api/client"
import { SiteFooter } from "./site-footer"
import { SiteHeader } from "./site-header"

export function BuyerSessionLayout() {
  const { expireSession } = useAuth()
  const navigate = useNavigate()

  useEffect(() => {
    return onUnauthorized((token) => {
      if (expireSession(token)) {
        navigate("/signin", { replace: true })
      }
    })
  }, [expireSession, navigate])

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
