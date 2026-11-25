import { expect, test } from '@playwright/test'
import { addWine, createRack, pickType, tomPick, watchErrors } from './helpers'

test('add by hand, open from the list, drink and undo, add bottles', async ({ page }) => {
  const done = watchErrors(page)
  const rackId = await createRack(page, 'Home rack', 3, 4)
  await addWine(page, { name: 'Hand Wine', rackId, slots: ['1,1', '1,2'], year: '2019' })

  // Saving lands on the map with the panel open.
  await expect(page).toHaveURL(/\/map\?wine=\d+/)
  const panel = page.locator('#panel .panel')
  await expect(panel.getByRole('heading', { name: 'Hand Wine' })).toBeVisible()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(2)

  // The list shows it; clicking the row opens the panel.
  await page.goto('/map')
  const row = page.locator('#wine-list .home__row', { hasText: 'Hand Wine' })
  await expect(row).toBeVisible()
  await row.click()
  await expect(panel.getByRole('heading', { name: 'Hand Wine' })).toBeVisible()

  // Drank it, then Undo, restores the bottle.
  await panel.locator('.panel__bottles li').first().getByRole('button', { name: 'Drank it' }).click()
  const toast = page.locator('#toast .toast')
  await expect(toast).toBeVisible()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(1)
  await toast.getByRole('button', { name: 'Undo' }).click()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(2)

  // Remove then Undo.
  await panel.locator('.panel__bottles li').first().getByRole('button', { name: 'Remove' }).click()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(1)
  await page.locator('#toast').getByRole('button', { name: 'Undo' }).click()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(2)

  // Add bottles from the panel's slot picker.
  await panel.locator('summary', { hasText: 'Add bottles' }).click()
  await panel.locator('#slot-table [data-key="2,1"]').click()
  await expect(panel.locator('#slot-count')).toHaveText('1 bottle selected')
  await panel.getByRole('button', { name: 'Add bottles' }).click()
  await expect(panel.locator('.panel__bottles li')).toHaveCount(3)
  done()
})

test('type chips and search filter the list', async ({ page }) => {
  const rackId = await createRack(page, 'Chip rack', 2, 2)
  await addWine(page, { name: 'Chip White', type: 'White', rackId, slots: ['1,1'] })
  await addWine(page, { name: 'Chip Red', type: 'Red', rackId, slots: ['1,2'] })
  await page.goto('/map')
  const rows = page.locator('#wine-list .home__row')
  const chip = rows.filter({ hasText: 'Chip White' })
  const red = rows.filter({ hasText: 'Chip Red' })
  await expect(chip).toHaveCount(1)
  await expect(red).toHaveCount(1)

  await page.locator('#type-chips [data-type="white"]').click()
  await expect(chip).toHaveCount(1)
  await expect(red).toHaveCount(0)
  await page.locator('#type-chips [data-type="white"]').click()
  await expect(red).toHaveCount(1)

  await page.locator('#wine-search').fill('Chip Red')
  await expect(red).toHaveCount(1)
  await expect(chip).toHaveCount(0)
})

test('a wine with a map point gets a pin that highlights on row hover', async ({ page }) => {
  const done = watchErrors(page)
  const rackId = await createRack(page, 'Pin rack', 2, 2)
  await page.goto('/wines/new/form')
  await page.locator('#name').fill('Pinned Wine')
  await pickType(page, 'Red')
  await tomPick(page, 'country', 'Bulgaria')
  await page.locator('summary', { hasText: 'Origin' }).click()
  await page.locator('#point-picker').click({ position: { x: 100, y: 100 } })
  await expect(page.locator('#location')).not.toHaveValue('')
  await page.locator('summary', { hasText: 'Bottles' }).click()
  await page.locator('#slot-rack').selectOption(String(rackId))
  await page.locator('#slot-table [data-key="1,1"]').click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page).toHaveURL(/\/map\?wine=\d+/)

  await page.goto('/map')
  await expect(page.locator('#map .pin').first()).toBeVisible()
  await page.locator('#wine-list .home__row', { hasText: 'Pinned Wine' }).hover()
  await expect(page.locator('#map .pin--hover')).toHaveCount(1)
  await page.mouse.move(0, 0)
  await expect(page.locator('#map .pin--hover')).toHaveCount(0)
  done()
})
