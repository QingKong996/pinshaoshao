import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { HttpResponse, http } from "msw"
import { expect, it, vi } from "vitest"
import { renderWithProviders } from "@/test/render"
import { server } from "@/test/server"
import { AdminShopsPage, AdminUsersPage } from "./accounts-page"

const account = {
  id: 1,
  username: "alice01",
  email: "alice@example.com",
  status: "active",
  created_at: "2026-11-09T12:00:00Z",
  updated_at: "2026-11-09T12:00:00Z",
}

it.each([
  { Page: AdminUsersPage, list: "users", name: "alice01", row: account },
  {
    Page: AdminShopsPage,
    list: "shops",
    name: "Example Shop",
    row: { ...account, name: "Example Shop", product_count: 2, on_shelf_product_count: 1, sku_count: 4 },
  },
])("updates a $list status and refreshes the account list", async ({ Page, list, name, row }) => {
  const user = userEvent.setup()
  let status = "active"
  const changeStatus = vi.fn(async ({ request }: { request: Request }) => {
    expect(await request.json()).toEqual({ status: "banned" })
    status = "banned"
    return new HttpResponse(null, { status: 204 })
  })
  server.use(
    http.get(`*/api/v1/admin/${list}`, () => HttpResponse.json({
      items: [{ ...row, status }], page: 1, page_size: 10, total: 1, total_pages: 1,
    })),
    http.patch(`*/api/v1/admin/${list}/1/status`, changeStatus),
  )

  renderWithProviders(<Page />)
  if (list === "shops") {
    expect(await screen.findByRole("link", { name })).toHaveAttribute("href", "/admin/shops/1")
  } else {
    expect(await screen.findByText(name)).toBeVisible()
  }

  await user.click(screen.getByRole("button", { name: "Ban" }))
  const dialog = await screen.findByRole("alertdialog", { name: `Ban “${name}”?` })
  await user.click(within(dialog).getByRole("button", { name: "Ban" }))

  expect(await screen.findByRole("button", { name: "Unban" })).toBeVisible()
  expect(changeStatus).toHaveBeenCalledOnce()
})
