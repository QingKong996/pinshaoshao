import {
  merchantLogin,
  merchantLogout,
  merchantRegister,
} from "../api/merchant"
import { MerchantAuthContext } from "./merchant-context"
import { createSessionAuth } from "./session-provider"
import type { MerchantRegisterRequest } from "../types"

const { Provider } = createSessionAuth<MerchantRegisterRequest>({
  context: MerchantAuthContext,
  storageKey: "pinshaoshao.merchant-session",
  login: merchantLogin,
  register: merchantRegister,
  logout: merchantLogout,
})

export const MerchantAuthProvider = Provider
