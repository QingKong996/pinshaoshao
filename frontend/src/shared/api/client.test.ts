import { HttpResponse, http } from "msw"
import { describe, expect, it, vi } from "vitest"
import {
  ApiError,
  apiClient,
  buyerApiClient,
  merchantApiClient,
  onUnauthorized,
  registerTokenProvider,
} from "@/shared/api/client"
import { describeApiError } from "@/shared/api/errors"
import { server } from "@/test/server"

describe("apiClient", () => {
  it("preserves the server error message and status", async () => {
    server.use(
      http.get("*/api/v1/error", () =>
        HttpResponse.json(
          { error: "category name already exists" },
          { status: 409 },
        ),
      ),
    )

    const error = await apiClient.get("/error").catch((reason) => reason)

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      name: "ApiError",
      status: 409,
      message: "category name already exists",
    })
  })

  it("uses a network error status when no response is received", async () => {
    server.use(http.get("*/api/v1/offline", () => HttpResponse.error()))

    await expect(apiClient.get("/offline")).rejects.toMatchObject({
      name: "ApiError",
      status: 0,
      message: "network error",
    })
  })

  it("notifies and unsubscribes unauthorized listeners", async () => {
    const listener = vi.fn()
    const unsubscribe = onUnauthorized(listener)
    server.use(
      http.get("*/api/v1/protected", () =>
        HttpResponse.json({ error: "expired" }, { status: 401 }),
      ),
    )

    await expect(
      apiClient.get("/protected", {
        headers: { Authorization: "Bearer current-token" },
      }),
    ).rejects.toMatchObject({ status: 401, message: "expired" })
    expect(listener).toHaveBeenCalledExactlyOnceWith("current-token")

    unsubscribe()
    await expect(
      apiClient.get("/protected", {
        headers: { Authorization: "Bearer current-token" },
      }),
    ).rejects.toMatchObject({ status: 401 })
    expect(listener).toHaveBeenCalledExactlyOnceWith("current-token")
  })

  it("does not notify session listeners for unauthenticated 401 responses", async () => {
    const listener = vi.fn()
    const unsubscribe = onUnauthorized(listener)
    server.use(
      http.post("*/api/v1/login", () =>
        HttpResponse.json({ error: "invalid credentials" }, { status: 401 }),
      ),
    )

    await expect(apiClient.post("/login", {})).rejects.toMatchObject({
      status: 401,
    })

    expect(listener).not.toHaveBeenCalled()
    unsubscribe()
  })

  it("falls back to the status when the response body has no error", async () => {
    server.use(
      http.get("*/api/v1/unavailable", () =>
        new HttpResponse(null, { status: 503 }),
      ),
    )

    await expect(apiClient.get("/unavailable")).rejects.toMatchObject({
      status: 503,
      message: "request failed with status 503",
    })
  })

  it("injects scoped tokens independently for buyer and merchant clients", async () => {
    const unregisterBuyer = registerTokenProvider("buyer", () => "buyer-token")
    const unregisterMerchant = registerTokenProvider(
      "merchant",
      () => "merchant-token",
    )
    const headers: Record<string, string | null> = {}

    server.use(
      http.get("*/api/v1/buyer-resource", ({ request }) => {
        headers.buyer = request.headers.get("Authorization")
        return HttpResponse.json({ ok: true })
      }),
      http.get("*/api/v1/merchant-resource", ({ request }) => {
        headers.merchant = request.headers.get("Authorization")
        return HttpResponse.json({ ok: true })
      }),
    )

    try {
      await buyerApiClient.get("/buyer-resource")
      await merchantApiClient.get("/merchant-resource")
    } finally {
      unregisterBuyer()
      unregisterMerchant()
    }

    expect(headers).toEqual({
      buyer: "Bearer buyer-token",
      merchant: "Bearer merchant-token",
    })
  })
})

describe("describeApiError", () => {
  const messages = {
    unknown: "unknown",
    network: "network",
    fallback: "fallback",
    statuses: {
      404: "not found",
      409: (error: ApiError) =>
        error.message === "taken" ? "already taken" : undefined,
    },
  }

  it("maps non-API, network, matched status, dynamic handler, and fallback errors", () => {
    expect(describeApiError(new Error("boom"), messages)).toBe("unknown")
    expect(describeApiError(new ApiError(0, "offline"), messages)).toBe(
      "network",
    )
    expect(describeApiError(new ApiError(404, "missing"), messages)).toBe(
      "not found",
    )
    expect(describeApiError(new ApiError(409, "taken"), messages)).toBe(
      "already taken",
    )
    expect(describeApiError(new ApiError(409, "other"), messages)).toBe(
      "fallback",
    )
    expect(describeApiError(new ApiError(503, "down"), messages)).toBe(
      "fallback",
    )
  })
})
