import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { HttpResponse, http } from "msw"
import { Route, Routes } from "react-router"
import { describe, expect, it } from "vitest"
import { merchantOrderQueryKeys } from "@/features/merchant-orders"
import { shipment } from "@/test/commerce-fixtures"
import { createTestQueryClient, renderWithProviders } from "@/test/render"
import { server } from "@/test/server"
import { MerchantOrderDetailRoute } from "./merchant-order-detail-route"

describe("MerchantOrderDetailRoute", () => {
  it("refreshes the order detail and invalidates the list after dispatch", async () => {
    const user = userEvent.setup()
    const queryClient = createTestQueryClient({ gcTime: 60_000 })
    const listKey = merchantOrderQueryKeys.orderList({ page: 1, page_size: 10 })
    queryClient.setQueryData(listKey, { items: [] })
    let shipped = false
    server.use(
      http.get("*/api/v1/merchant/orders/4", () =>
        HttpResponse.json({
          id: 4,
          order_id: 12,
          status: shipped ? "shipped" : "awaiting_shipment",
          total_amount_cents: 1999,
          item_count: 1,
          paid_at: "2026-11-24T08:00:00Z",
          created_at: "2026-11-24T08:00:00Z",
          updated_at: "2026-11-24T08:00:00Z",
          items: [],
        }),
      ),
      http.get("*/api/v1/merchant/orders/4/receiver", () =>
        HttpResponse.json({
          receiver_name: "Receiver",
          receiver_phone: "1234567890",
          shipping_address: "Shanghai",
        }),
      ),
      http.post("*/api/v1/merchant/shipments", () => {
        shipped = true
        return HttpResponse.json(shipment, { status: 201 })
      }),
    )

    renderWithProviders(
      <Routes>
        <Route
          path="/merchant/orders/:subOrderID"
          element={<MerchantOrderDetailRoute />}
        />
      </Routes>,
      { queryClient, initialEntries: ["/merchant/orders/4"] },
    )

    await user.click(await screen.findByRole("button", { name: "Ship" }))
    const dialog = await screen.findByRole("dialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Create shipment" }),
    )

    expect(await screen.findByText("Shipped")).toBeVisible()
    expect(screen.queryByRole("button", { name: "Ship" })).not.toBeInTheDocument()
    expect(queryClient.getQueryState(listKey)?.isInvalidated).toBe(true)
  })
})
