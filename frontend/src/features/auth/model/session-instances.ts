import {
  merchantLogin,
  merchantLogout,
  merchantRegister,
} from "../api/merchant"
import { login, logout, register } from "../api/user"
import type { MerchantRegisterRequest, RegisterRequest } from "../types"
import { createSessionAuth } from "./session-auth"

export const userAuth = createSessionAuth<RegisterRequest>({
  name: "UserAuthProvider",
  authScope: "buyer",
  storageKey: "pinshaoshao.session",
  login,
  register,
  logout,
})

export const merchantAuth = createSessionAuth<MerchantRegisterRequest>({
  name: "MerchantAuthProvider",
  authScope: "merchant",
  storageKey: "pinshaoshao.merchant-session",
  login: merchantLogin,
  register: merchantRegister,
  logout: merchantLogout,
})
