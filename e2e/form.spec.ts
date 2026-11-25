import { expect, test } from '@playwright/test'
import { createRack, png, tomPick, watchErrors } from './helpers'

test('scan flow reaches the prefilled form and saves', async ({ page }) => {
  const done = watchErrors(page)
  const rackId = await createRack(page, 'Scan rack', 2, 3)
  await page.goto('/wines/scan')
  await page.locator('#front').setInputFiles({ name: 'front.png', mimeType: 'image/png', buffer: png() })
  await expect(page.locator('#front-preview')).toBeVisible()
  await page.locator('#back').setInputFiles({ name: 'back.png', mimeType: 'image/png', buffer: png(20, 90, 40) })
  await page.getByRole('button', { name: 'Scan' }).click()

  // scan -> poll -> form
  await page.waitForURL(/\/wines\/new\/form\?scan=/, { timeout: 15_000 })
  await expect(page.locator('#name')).toHaveValue('Test Misket')
  await expect(page.locator('input[name=colour][value=white]')).toBeChecked()
  await expect(page.locator('input[name=style][value=still]')).toBeChecked()
  await expect(page.locator('#year')).toHaveValue('2021')
  await expect(page.locator('#country')).toHaveValue('BG')
  await expect(page.locator('#grapes + .ts-wrapper .item')).toContainText('Misket')

  await page.locator('summary', { hasText: 'Bottles' }).click()
  await page.locator('#slot-rack').selectOption(String(rackId))
  await page.locator('#slot-table [data-key="1,1"]').click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page).toHaveURL(/\/map\?wine=\d+/)
  await expect(page.locator('#panel .panel h2')).toHaveText('Test Misket')
  await expect(page.locator('#panel .panel__photos img')).toBeVisible()
  done()
})

test('TomSelect fields and the region toggle', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/new/form')
  await page.locator('summary', { hasText: 'Origin' }).click()

  // Country is a TomSelect; Bulgaria has PDO regions so the free text hides.
  await tomPick(page, 'country', 'Bulgaria')
  await expect(page.locator('#country')).toHaveValue('BG')
  await expect(page.locator('#pdo-field')).toBeVisible()
  await expect(page.locator('#free-region')).toBeHidden()

  // A country without PDO regions shows the free-text region instead.
  await tomPick(page, 'country', 'Argentina')
  await expect(page.locator('#free-region')).toBeVisible()
  await expect(page.locator('#pdo-field')).toBeHidden()

  // Multi-create: type a new grape and press Enter.
  const grapes = page.locator('#grapes + .ts-wrapper')
  await grapes.locator('.ts-control').click()
  await grapes.locator('input').pressSequentially('Zweigelt')
  await page.keyboard.press('Enter')
  await expect(grapes.locator('.item')).toContainText('Zweigelt')
  done()
})

test('point picker renders and its clear button works', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/new/form')
  await page.locator('summary', { hasText: 'Origin' }).click()
  await expect(page.locator('#point-picker canvas.maplibregl-canvas')).toBeVisible()
  await page.locator('#point-picker').click({ position: { x: 60, y: 60 } })
  await expect(page.locator('#location')).not.toHaveValue('')
  await page.locator('#point-picker-clear').click()
  await expect(page.locator('#location')).toHaveValue('')
  done()
})

test('slot picker keeps its slots after a failed save', async ({ page }) => {
  const rackId = await createRack(page, 'Picker rack', 2, 3)
  await page.goto('/wines/new/form')
  // Leave Name empty past the browser check by removing "required".
  await page.locator('[required]').evaluateAll((els) => {
    for (const e of els) e.removeAttribute('required')
  })
  await page.locator('summary', { hasText: 'Bottles' }).click()
  await page.locator('#slot-rack').selectOption(String(rackId))
  await page.locator('#slot-table [data-key="1,2"]').click()
  await page.locator('#slot-table [data-key="2,3"]').click()
  await page.getByRole('button', { name: 'Save' }).click()
  // Server answers 422 and redraws the form.
  await expect(page.locator('[role=alert]').first()).toBeVisible()
  const bottles = page.locator('details', { has: page.locator('summary', { hasText: 'Bottles' }) })
  if (!(await bottles.evaluate((d) => (d as HTMLDetailsElement).open))) {
    await bottles.locator('summary').click()
  }
  await expect(bottles).toHaveAttribute('open', '')
  await expect(page.locator('#slot-rack')).toHaveValue(String(rackId))
  await expect(page.locator('#slot-table [data-key="1,2"]')).toHaveClass(/picked/)
  await expect(page.locator('#slot-table [data-key="2,3"]')).toHaveClass(/picked/)
  await expect(page.locator('#slot-count')).toHaveText('2 bottles selected')
})
