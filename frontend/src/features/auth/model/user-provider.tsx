import {
  login,
  logout,
  register,
} from "../api/user"
import { UserAuthContext } from "./user-context"
import { createSessionAuth } from "./session-provider"
import type { RegisterRequest } from "../types"

const { Provider } = createSessionAuth<RegisterRequest>({
  context: UserAuthContext,
  storageKey: "pinshaoshao.session",
  login,
  register,
  logout,
})

export const UserAuthProvider = Provider
