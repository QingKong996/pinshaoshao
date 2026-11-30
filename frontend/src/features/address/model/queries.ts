import { useQuery } from "@tanstack/react-query"
import { listAddresses } from "../api/addresses"

export const addressQueryKeys = {
  addresses: () => ["addresses"] as const,
}

export function useAddresses(enabled = true) {
  return useQuery({
    queryKey: addressQueryKeys.addresses(),
    queryFn: listAddresses,
    enabled,
  })
}
