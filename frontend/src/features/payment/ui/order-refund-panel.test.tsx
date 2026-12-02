import { act, screen } from "@testing-library/react"
import { HttpResponse, http } from "msw"
import { describe, expect, it, vi } from "vitest"
import { renderWithProviders } from "@/test/render"
import { server } from "@/test/server"
import type { OrderPayment } from "../types"
import { OrderRefundPanel } from "./order-refund-panel"

const basePayment = {
  payment_no: "4f2614df-f674-4b5e-a9e4-3fc5e7f62013",
  order_id: 7,
  provider: "mockpay",
  provider_transaction_id: "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98",
  awaiting_provider_result: false,
  amount_cents: 3998,
  paid_at: "2026-11-24T12:05:00Z",
  created_at: "2026-11-24T12:00:00Z",
  updated_at: "2026-11-24T12:05:00Z",
}

function refundResponse(status: "pending" | "succeeded") {
  const succeeded = status === "succeeded"
  return {
    ...basePayment,
    status: "succeeded",
    refund: {
      refund_no: "a1c6cfe8-e77b-4ac2-b8bf-c6a0f56673f1",
      amount_cents: 3998,
      reason: "order_cancelled_after_payment",
      status,
      provider_refund_no: succeeded
        ? "b6b2d7f3-6f28-4f24-a9df-6a1d3b7cfb19"
        : null,
      refunded_at: succeeded ? "2026-11-24T12:10:00Z" : null,
      failed_at: null,
      created_at: "2026-11-24T12:05:00Z",
      updated_at: "2026-11-24T12:10:00Z",
    },
  }
}

describe("OrderRefundPanel", () => {
  it.each([
    ["pending", "Refund in progress"],
    ["succeeded", "Refunded"],
  ] as const)("renders a %s refund", async (status, label) => {
    server.use(
      http.get("*/api/v1/orders/7/payment", () =>
        HttpResponse.json(refundResponse(status)),
      ),
    )

    renderWithProviders(<OrderRefundPanel orderID={7} />)

    expect(await screen.findByText("Refund")).toBeVisible()
    expect(screen.getByText(label)).toBeVisible()
    expect(screen.getByText("Refund amount")).toBeVisible()
  })

  it("shows a refund awaiting review after automatic retries stop", async () => {
    const pending = refundResponse("pending")
    server.use(
      http.get("*/api/v1/orders/7/payment", () => HttpResponse.json({
        ...pending,
        refund: { ...pending.refund, retry_stopped: true },
      })),
    )
    renderWithProviders(<OrderRefundPanel orderID={7} />)
    expect(await screen.findByText("Refund under review")).toBeVisible()
    expect(screen.queryByText("Refund failed")).not.toBeInTheDocument()
  })

  it("polls for a late refund and stops after it succeeds", async () => {
    vi.useFakeTimers()
    const intervalSpy = vi.spyOn(globalThis, "setInterval")
    const response = vi
      .fn()
      .mockReturnValueOnce({
        ...basePayment,
        status: "closed",
        paid_at: null,
        awaiting_provider_result: true,
      })
      .mockReturnValueOnce(refundResponse("pending"))
      .mockReturnValue(refundResponse("succeeded"))
    server.use(
      http.get("*/api/v1/orders/7/payment", () => HttpResponse.json(response())),
    )
    const { queryClient, unmount } = renderWithProviders(
      <OrderRefundPanel orderID={7} />,
    )
    const waitForPayment = (predicate: () => boolean) => {
      if (predicate()) return Promise.resolve()
      return new Promise<void>((resolve) => {
        const unsubscribe = queryClient.getQueryCache().subscribe(() => {
          if (!predicate()) return
          unsubscribe()
          resolve()
        })
      })
    }
    const paymentKey = ["payment", "order", 7]

    try {
      await act(async () => {
        await waitForPayment(
          () => queryClient.getQueryState(paymentKey)?.status === "success",
        )
        await vi.advanceTimersByTimeAsync(1)
      })
      expect(screen.queryByText("Refund")).not.toBeInTheDocument()
      expect(intervalSpy).toHaveBeenCalledWith(expect.any(Function), 5_000)

      for (const status of ["pending", "succeeded"]) {
        await act(async () => {
          await vi.advanceTimersByTimeAsync(5_000)
          await waitForPayment(
            () =>
              queryClient.getQueryData<OrderPayment>(paymentKey)?.refund?.status ===
              status,
          )
          await vi.advanceTimersByTimeAsync(1)
        })
      }

      expect(screen.getByText("Refunded")).toBeVisible()
      await act(async () => vi.advanceTimersByTimeAsync(10_000))
      expect(response).toHaveBeenCalledTimes(3)
    } finally {
      unmount()
      intervalSpy.mockRestore()
      vi.useRealTimers()
    }
  })

  it("stops polling when provider reconciliation is stopped", async () => {
    vi.useFakeTimers()
    const response = vi.fn(() => ({
      ...basePayment,
      status: "closed",
      paid_at: null,
      awaiting_provider_result: false,
    }))
    server.use(
      http.get("*/api/v1/orders/7/payment", () =>
        HttpResponse.json(response()),
      ),
    )
    const { queryClient, unmount } = renderWithProviders(
      <OrderRefundPanel orderID={7} />,
    )
    const waitForPayment = (predicate: () => boolean) => {
      if (predicate()) return Promise.resolve()
      return new Promise<void>((resolve) => {
        const unsubscribe = queryClient.getQueryCache().subscribe(() => {
          if (!predicate()) return
          unsubscribe()
          resolve()
        })
      })
    }
    const paymentKey = ["payment", "order", 7]

    try {
      await act(async () => {
        await waitForPayment(
          () => queryClient.getQueryState(paymentKey)?.status === "success",
        )
        await vi.advanceTimersByTimeAsync(1)
      })
      await act(async () => vi.advanceTimersByTimeAsync(10_000))

      expect(screen.queryByText("Refund")).not.toBeInTheDocument()
      expect(response).toHaveBeenCalledTimes(1)
    } finally {
      unmount()
      vi.useRealTimers()
    }
  })
})
