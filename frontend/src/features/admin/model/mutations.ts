import { useMutation, useQueryClient } from "@tanstack/react-query"
import { updateShopStatus, updateUserStatus } from "../api/admin"
import type { AccountStatus } from "../types"
import { adminQueryKeys } from "./queries"

export function useUpdateUserStatus() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      userID,
      status,
    }: {
      userID: number
      status: AccountStatus
    }) => updateUserStatus(userID, status),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.users(),
      })
    },
  })
}

export function useUpdateShopStatus() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      shopID,
      status,
    }: {
      shopID: number
      status: AccountStatus
    }) => updateShopStatus(shopID, status),
    onSuccess: (_data, variables) => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.shops() })
      void queryClient.invalidateQueries({
        queryKey: adminQueryKeys.shop(variables.shopID),
      })
    },
  })
}
