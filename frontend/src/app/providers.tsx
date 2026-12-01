import type { ReactNode } from "react"
import { QueryClientProvider } from "@tanstack/react-query"
import { AdminAuthProvider } from "@/features/admin"
import { MerchantAuthProvider, UserAuthProvider } from "@/features/auth"
import { clearSessionCache, queryClient } from "./query-client"

export function AppProviders({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={queryClient}>
      <UserAuthProvider onBeforeSessionChange={clearSessionCache}>
        <MerchantAuthProvider onBeforeSessionChange={clearSessionCache}>
          <AdminAuthProvider onBeforeSessionChange={clearSessionCache}>
            {children}
          </AdminAuthProvider>
        </MerchantAuthProvider>
      </UserAuthProvider>
    </QueryClientProvider>
  )
}
