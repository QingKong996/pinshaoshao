import { buyerApiClient } from "@/shared/api/client"
import type { Address, AddressInput } from "../types"

export async function listAddresses() {
  const { data } = await buyerApiClient.get<Address[]>("/addresses")
  return data
}

export async function createAddress(input: AddressInput) {
  const { data } = await buyerApiClient.post<Address>("/addresses", input)
  return data
}

export async function updateAddress(addressID: number, input: AddressInput) {
  const { data } = await buyerApiClient.put<Address>(
    `/addresses/${addressID}`,
    input,
  )
  return data
}

export async function deleteAddress(addressID: number) {
  await buyerApiClient.delete(`/addresses/${addressID}`)
}

export async function setDefaultAddress(addressID: number) {
  const { data } = await buyerApiClient.post<Address>(
    `/addresses/${addressID}/default`,
  )
  return data
}
