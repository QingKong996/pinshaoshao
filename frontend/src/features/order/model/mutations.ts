import { useMutation, useQueryClient } from "@tanstack/react-query"
import { cancelOrder, createDirectOrder, createOrder } from "../api/orders"
import type { CreateDirectOrderInput, CreateOrderInput } from "../types"
import { orderQueryKeys } from "./queries"

export function useCreateOrder(onOrderCreated?: () => void) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (input: CreateOrderInput) => createOrder(input),
    onSuccess: (order) => {
      queryClient.setQueryData(orderQueryKeys.order(order.id), order)
      void queryClient.invalidateQueries({
        queryKey: orderQueryKeys.orders(),
      })
      onOrderCreated?.()
    },
  })
}

export function useCreateDirectOrder(onOrderCreated?: () => void) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (input: CreateDirectOrderInput) => createDirectOrder(input),
    onSuccess: (order) => {
      queryClient.setQueryData(orderQueryKeys.order(order.id), order)
      void queryClient.invalidateQueries({
        queryKey: orderQueryKeys.orders(),
      })
      onOrderCreated?.()
    },
  })
}

export function useCancelOrder(orderID: number, onOrderCancelled?: () => void) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: () => cancelOrder(orderID),
    onSuccess: (order) => {
      queryClient.setQueryData(orderQueryKeys.order(orderID), order)
      void queryClient.invalidateQueries({
        queryKey: orderQueryKeys.order(orderID),
      })
      void queryClient.invalidateQueries({
        queryKey: orderQueryKeys.orders(),
      })
      onOrderCancelled?.()
    },
  })
}
