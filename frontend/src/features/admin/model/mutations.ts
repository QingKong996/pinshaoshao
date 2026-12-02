import { useMutation, useQueryClient } from "@tanstack/react-query"
import { updateShopStatus, updateUserStatus } from "../api/admin"
import type { AccountList, AccountStatus } from "../types"
import { adminQueryKeys } from "./queries"

export function useUpdateAccountStatus(list: AccountList) {
  const queryClient = useQueryClient()
  const updateStatus = list === "users" ? updateUserStatus : updateShopStatus
  return useMutation({
    mutationFn: ({ id, status }: { id: number; status: AccountStatus }) =>
      updateStatus(id, status),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminQueryKeys.accounts(list) })
    },
  })
}
