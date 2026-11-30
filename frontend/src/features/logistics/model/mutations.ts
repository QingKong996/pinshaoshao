import { useMutation, useQueryClient } from "@tanstack/react-query"
import { createShipment } from "../api/shipments"
import type { CreateShipmentInput } from "../types"
import { shipmentQueryKeys } from "./queries"

export function useCreateShipment() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (input: CreateShipmentInput) => createShipment(input),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: shipmentQueryKeys.all(),
      })
    },
  })
}
