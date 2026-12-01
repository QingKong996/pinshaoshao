import { createContext } from "react"
import type { AdminLoginRequest, AdminSession } from "../types"

export type AdminAuthContextValue = {
  session: AdminSession | null
  signIn: (credentials: AdminLoginRequest) => Promise<void>
  signOut: () => Promise<void>
  expireSession: (token: string) => boolean
}

export const AdminAuthContext =
  createContext<AdminAuthContextValue | null>(null)
