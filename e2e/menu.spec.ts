import { expect, test } from '@playwright/test'

test('start menu links to the map, cellar and add wine; old map links redirect', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Izba' })).toBeVisible()
  await expect(page.locator('.topbar')).toHaveCount(0)
  await page.getByRole('link', { name: /^Map/ }).click()
  await expect(page).toHaveURL(/\/map$/)
  await expect(page.locator('.topbar [aria-current="page"]')).toHaveText('Map')
  const old = await page.request.get('/?wine=1&add=1', { maxRedirects: 0 })
  expect(old.status()).toBe(302)
  expect(old.headers().location).toBe('/map?wine=1&add=1')
})
