import { createMockAuth } from "@/mock/auth/provider"
import {
  MOCKPAY_SESSION_STORAGE_KEY,
  mockPayApiClient,
} from "../api/client"

export const mockPaymentAuth = createMockAuth({
  client: mockPayApiClient,
  signInPath: "/mockpay/signin",
  storageKey: MOCKPAY_SESSION_STORAGE_KEY,
})
