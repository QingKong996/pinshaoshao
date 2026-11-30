import type { ReactNode } from "react"
import { QueryClientProvider } from "@tanstack/react-query"
import { renderHook, waitFor } from "@testing-library/react"
import { HttpResponse, http } from "msw"
import { afterEach, beforeEach, describe, expect, it } from "vitest"
import type {
  OrderShipmentListResult,
  Shipment,
} from "@/features/logistics/types"
import { registerTokenProvider } from "@/shared/api/client"
import { createTestQueryClient } from "@/test/render"
import { server } from "@/test/server"
import { useCreateShipment } from "./mutations"
import { useOrderShipments } from "./queries"

const shipmentSummary = {
  shipment_no: "4f2614df-f674-4b5e-a9e4-3fc5e7f62013",
  sub_order_id: 4,
  order_id: 12,
  status: "in_transit" as const,
  carrier: "SF Express",
  tracking_no: "SF123456789",
  item_summary: "Keyboard x1",
  receiver_name: "Receiver",
  receiver_phone: "1234567890",
  current_location: "Shanghai",
  shipped_at: "2026-11-24T08:00:00Z",
  delivered_at: null,
  created_at: "2026-11-24T08:00:00Z",
  updated_at: "2026-11-24T09:00:00Z",
}

function wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={createTestQueryClient()}>
      {children}
    </QueryClientProvider>
  )
}

describe("logistics queries", () => {
  let unregisterBuyer: (() => void) | undefined
  let unregisterMerchant: (() => void) | undefined

  beforeEach(() => {
    unregisterBuyer = registerTokenProvider("buyer", () => "buyer-token")
    unregisterMerchant = registerTokenProvider(
      "merchant",
      () => "merchant-token",
    )
  })

  afterEach(() => {
    unregisterBuyer?.()
    unregisterMerchant?.()
  })

  it("loads buyer shipments for an order", async () => {
    let orderID: string | null = null
    let authorization: string | null = null
    const response: OrderShipmentListResult = {
      items: [shipmentSummary],
    }
    server.use(
      http.get("*/api/v1/shipments", ({ request }) => {
        const url = new URL(request.url)
        orderID = url.searchParams.get("order_id")
        authorization = request.headers.get("Authorization")
        return HttpResponse.json(response)
      }),
    )

    const query = renderHook(() => useOrderShipments(12), { wrapper })

    await waitFor(() => {
      expect(query.result.current.isSuccess).toBe(true)
    })
    expect(orderID).toBe("12")
    expect(authorization).toBe("Bearer buyer-token")
    expect(query.result.current.data).toEqual(response)
  })

  it("creates a merchant shipment", async () => {
    let requestBody: unknown = null
    let authorization: string | null = null
    const created: Shipment = {
      ...shipmentSummary,
      receiver: {
        name: "Receiver",
        phone: "1234567890",
        address: "Shanghai",
      },
      origin_city: "Shanghai",
      destination_city: "Hangzhou",
      events: [],
    }
    server.use(
      http.post("*/api/v1/merchant/shipments", async ({ request }) => {
        authorization = request.headers.get("Authorization")
        requestBody = await request.json()
        return HttpResponse.json(created, { status: 201 })
      }),
    )

    const mutation = renderHook(() => useCreateShipment(), { wrapper })

    const result = await mutation.result.current.mutateAsync({
      sub_order_id: 4,
      carrier: "SF Express",
    })

    expect(result).toEqual(created)
    expect(authorization).toBe("Bearer merchant-token")
    expect(requestBody).toEqual({
      sub_order_id: 4,
      carrier: "SF Express",
    })
  })
})
