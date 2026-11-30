import { merchantAuth, userAuth } from "./session-instances"

export const UserAuthContext = userAuth.Context
export const UserAuthProvider = userAuth.Provider

export const MerchantAuthContext = merchantAuth.Context
export const MerchantAuthProvider = merchantAuth.Provider
