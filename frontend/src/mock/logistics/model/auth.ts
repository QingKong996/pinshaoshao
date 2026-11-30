import { createMockAuth } from "@/mock/auth/provider"
import {
  MOCK_LOGISTICS_SESSION_STORAGE_KEY,
  mockLogisticsApiClient,
} from "../api/client"

export const mockLogisticsAuth = createMockAuth({
  client: mockLogisticsApiClient,
  signInPath: "/mocklogistics/signin",
  storageKey: MOCK_LOGISTICS_SESSION_STORAGE_KEY,
})
