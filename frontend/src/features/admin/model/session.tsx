import { useMemo, type ReactNode } from "react"
import { createSessionState } from "@/shared/hooks/use-session-state"
import { adminLogin, adminLogout } from "../api/admin"
import { AdminAuthContext, type AdminAuthContextValue } from "./session-context"

const useSessionState = createSessionState({
  authScope: "admin",
  storageKey: "pinshaoshao.admin-session",
  login: adminLogin,
  logout: adminLogout,
})

export function AdminAuthProvider({
  children,
  onBeforeSessionChange,
}: {
  children: ReactNode
  onBeforeSessionChange: () => void
}) {
  const { session, signIn, signOut, expireSession } =
    useSessionState(onBeforeSessionChange)
  const value = useMemo<AdminAuthContextValue>(
    () => ({ session, signIn, signOut, expireSession }),
    [session, signIn, signOut, expireSession],
  )

  return (
    <AdminAuthContext.Provider value={value}>
      {children}
    </AdminAuthContext.Provider>
  )
}
