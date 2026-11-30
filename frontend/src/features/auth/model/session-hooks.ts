import { merchantAuth, userAuth } from "./session-instances"

export const useAuth = userAuth.useAuth
export const useMerchantAuth = merchantAuth.useAuth
export const useMerchantSession = merchantAuth.useRequiredSession
