import { useMutation, useQueryClient } from "@tanstack/react-query"
import {
  createAddress,
  deleteAddress,
  setDefaultAddress,
  updateAddress,
} from "../api/addresses"
import type { AddressInput } from "../types"
import { addressQueryKeys } from "./queries"

type UpdateAddressVariables = {
  addressID: number
  input: AddressInput
}

function useAddressMutationInvalidation() {
  const queryClient = useQueryClient()
  return () =>
    queryClient.invalidateQueries({
      queryKey: addressQueryKeys.addresses(),
    })
}

export function useCreateAddress() {
  const invalidate = useAddressMutationInvalidation()
  return useMutation({
    mutationFn: (input: AddressInput) => createAddress(input),
    onSuccess: invalidate,
  })
}

export function useUpdateAddress() {
  const invalidate = useAddressMutationInvalidation()
  return useMutation({
    mutationFn: ({ addressID, input }: UpdateAddressVariables) =>
      updateAddress(addressID, input),
    onSuccess: invalidate,
  })
}

export function useDeleteAddress() {
  const invalidate = useAddressMutationInvalidation()
  return useMutation({
    mutationFn: (addressID: number) => deleteAddress(addressID),
    onSuccess: invalidate,
  })
}

export function useSetDefaultAddress() {
  const invalidate = useAddressMutationInvalidation()
  return useMutation({
    mutationFn: (addressID: number) => setDefaultAddress(addressID),
    onSuccess: invalidate,
  })
}
