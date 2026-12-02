import { expect, test } from "@playwright/test"

const session = { username: "merchant", token: "test-session" }
const dashboard = {
  product_count: 0,
  on_shelf_product_count: 0,
  sku_count: 0,
  category_count: 0,
  total_stock: 0,
  inventory_value_cents: 0,
  out_of_stock_sku_count: 0,
}

test("merchant navigation collapses on desktop and opens as a dialog on mobile", async ({ page }) => {
  await page.addInitScript((storedSession) => {
    localStorage.setItem("pinshaoshao.merchant-session", JSON.stringify(storedSession))
  }, session)
  await page.route("**/api/v1/merchant/dashboard", (route) => route.fulfill({ json: dashboard }))
  await page.route("**/api/v1/merchant/shop", (route) => route.fulfill({ json: { name: "Shop" } }))
  await page.goto("/merchant/dashboard")

  const sidebar = page.locator('[data-slot="sidebar"][data-state]')
  await expect(sidebar).toHaveAttribute("data-state", "expanded")
  await sidebar.locator('[data-slot="sidebar-trigger"]').click()
  await expect(sidebar).toHaveAttribute("data-state", "collapsed")
  await page.keyboard.press("Control+b")
  await expect(sidebar).toHaveAttribute("data-state", "expanded")

  await page.setViewportSize({ width: 600, height: 850 })
  await page.locator('header [data-slot="sidebar-trigger"]:visible').click()
  const drawer = page.getByRole("dialog")
  await expect(drawer.getByRole("link", { name: "Orders", exact: true })).toBeVisible()
  await expect(drawer.getByRole("link", { name: "Inventory", exact: true })).toBeVisible()
  await page.keyboard.press("Escape")
  await expect(drawer).toBeHidden()
})
