import { screen, waitFor } from "@testing-library/react"
import { HttpResponse, http } from "msw"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { registerTestToken, renderWithProviders } from "@/test/render"
import { server } from "@/test/server"
import { FeedPage } from "./feed-page"

const useInViewMock = vi.hoisted(() => vi.fn())

vi.mock("react-intersection-observer", () => ({
  useInView: useInViewMock,
}))

function feedItem(id: number, name: string) {
  return {
    id,
    shop_id: 1,
    shop_name: "Example shop",
    name,
    description: "Freshly listed",
    category_name: "Food",
    min_price_cents: 1999,
    max_price_cents: 2999,
  }
}

describe("FeedPage", () => {
  let unregisterToken: (() => void) | undefined

  beforeEach(() => {
    unregisterToken = registerTestToken("buyer", "token")
    useInViewMock.mockReturnValue({
      ref: () => undefined,
      inView: true,
    })
  })

  afterEach(() => {
    unregisterToken?.()
  })

  it("loads the next page automatically before the feed bottom", async () => {
    const requests: number[] = []
    const cursors: Array<string | null> = []
    const authorizations: Array<string | null> = []
    server.use(
      http.get("*/api/v1/feed", ({ request }) => {
        const url = new URL(request.url)
        const page = Number(url.searchParams.get("page"))
        requests.push(page)
        cursors.push(url.searchParams.get("after_product_id"))
        authorizations.push(request.headers.get("Authorization"))

        if (page === 1) {
          return HttpResponse.json({
            items: [feedItem(1, "Product 1"), feedItem(2, "Product 2")],
            page: 1,
            page_size: 20,
            total: 3,
            total_pages: 2,
            next_product_id: 2,
          })
        }
        return HttpResponse.json({
          items: [feedItem(3, "Product 3")],
          page: 2,
          page_size: 20,
          total: 3,
          total_pages: 2,
          next_product_id: null,
        })
      }),
    )

    renderWithProviders(<FeedPage />)

    expect(await screen.findByText("Product 1")).toBeInTheDocument()
    expect(await screen.findByText("Product 3")).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: /Product 1/ }),
    ).toHaveAttribute("href", "/products/1")
    await waitFor(() => expect(requests).toEqual([1, 2]))
    expect(cursors).toEqual([null, "2"])
    expect(authorizations).toEqual(["Bearer token", "Bearer token"])
    expect(screen.getByText("Showing 3 of 3 products")).toBeInTheDocument()
    expect(
      screen.getAllByRole("img", { name: "Product image placeholder" }),
    ).toHaveLength(3)
    expect(screen.queryByText("In stock")).not.toBeInTheDocument()
    expect(screen.queryByText("8 left")).not.toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Load more" }),
    ).not.toBeInTheDocument()
    expect(useInViewMock).toHaveBeenCalledWith({
      rootMargin: "0px 0px 1200px 0px",
    })
  })

  it("shows the load error when the first page fails", async () => {
    server.use(
      http.get(
        "*/api/v1/feed",
        () => new HttpResponse(null, { status: 500 }),
      ),
    )

    renderWithProviders(<FeedPage />)

    expect(await screen.findByText("Could not load your feed")).toBeInTheDocument()
    expect(
      await screen.findByText(
        "The feed is temporarily unavailable. Please try again.",
      ),
    ).toBeInTheDocument()
  })
})
