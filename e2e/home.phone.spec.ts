import { expect, test } from '@playwright/test'
import { addWine, createRack, watchErrors } from './helpers'

test('the map page fits the phone and shows the list sheet handle', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/map')
  const fits = await page.evaluate(
    () => document.documentElement.scrollWidth <= window.innerWidth,
  )
  expect(fits).toBe(true)
  await expect(page.locator('.home__list .sheet__handle')).toBeVisible()
  await expect(page.locator('#wine-search')).toBeVisible()
  done()
})

test('tapping the handle cycles the list sheet through its heights', async ({ page }) => {
  await page.goto('/map')
  const list = page.locator('#list-pane')
  const frac = async () =>
    Math.round(
      ((await list.evaluate((e) => e.getBoundingClientRect().height)) /
        (await page.evaluate(() => window.innerHeight))) *
        100,
    )
  await expect.poll(frac).toBe(50)
  await page.locator('.home__list .sheet__handle').tap()
  await expect.poll(frac).toBe(90)
  await page.locator('.home__list .sheet__handle').tap()
  await expect.poll(frac).toBe(15)
  await page.locator('.home__list .sheet__handle').tap()
  await expect.poll(frac).toBe(50)
})

test('a list row opens the panel sheet and the close button closes it', async ({ page }) => {
  const done = watchErrors(page)
  const rackId = await createRack(page, 'Phone rack', 2, 3)
  await addWine(page, { name: 'Phone Wine', rackId, slots: ['1,1'] })
  // Let the panel fetch from the post-save redirect finish before leaving.
  await expect(page.locator('#panel .panel')).toBeVisible()
  await page.goto('/map')

  const topbar = page.locator('.topbar')
  const panel = page.locator('#panel')
  // The top bar is on screen and nothing paints over it.
  const topbarClear = () =>
    topbar.evaluate((el) => {
      const r = el.getBoundingClientRect()
      const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
      return r.top >= 0 && r.bottom > 0 && !!hit && el.contains(hit)
    })

  await expect(topbar).toBeVisible()
  await page.locator('#wine-list .home__row', { hasText: 'Phone Wine' }).tap()
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('heading', { name: 'Phone Wine' })).toBeVisible()
  expect(await topbarClear()).toBe(true)

  await panel.locator('[data-panel-close]').tap()
  await expect(panel).toBeHidden()
  await expect(topbar).toBeVisible()
  expect(await topbarClear()).toBe(true)
  done()
})

test('dragging the handle up settles the list sheet on the nearest height', async ({ page }) => {
  await page.goto('/map')
  const list = page.locator('#list-pane')
  const handle = page.locator('.home__list .sheet__handle')
  const box = await handle.boundingBox()
  if (!box) throw new Error('no handle')
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x, y - 150, { steps: 6 })
  await page.mouse.up()
  await expect(list).toHaveAttribute('data-snap', '90')
})

test('chips and Show finished meet the 44px tap size; the chip row scrolls to Fortified', async ({ page }) => {
  await page.goto('/map')
  for (const chip of await page.locator('#type-chips .chip').all()) {
    const box = await chip.boundingBox()
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44)
  }
  const fin = await page.locator('.home__finished').boundingBox()
  expect(fin?.height ?? 0).toBeGreaterThanOrEqual(44)
  const fortified = page.locator('#type-chips [data-type="fortified"]')
  await fortified.scrollIntoViewIfNeeded()
  await fortified.tap()
  await expect(fortified).toHaveAttribute('aria-pressed', 'true')
})

test('the panel keeps its scroll after Drank it and shows the slot error', async ({ page }) => {
  const rackId = await createRack(page, 'Scroll rack', 6, 8)
  await addWine(page, { name: 'Scroll Wine', rackId, slots: ['1,1', '1,2', '1,3', '1,4', '1,5', '1,6', '1,7'] })
  await expect(page.locator('#panel .panel')).toBeVisible()
  const wineId = new URL(page.url()).searchParams.get('wine')
  const panel = page.locator('#panel')

  // Seven bottles make the panel tall; scroll a little, then drink one.
  const max = await panel.evaluate((e) => e.scrollHeight - e.clientHeight)
  expect(max).toBeGreaterThan(200)
  await panel.evaluate((e) => {
    e.scrollTop = 60
  })
  await panel.evaluate((e) => {
    e.querySelector<HTMLButtonElement>('.panel__bottles li button')?.click()
  })
  await expect(panel.locator('.panel__bottles li')).toHaveCount(6)
  await expect(page.locator('#toast .toast')).toBeVisible()
  expect(await panel.evaluate((e) => e.scrollTop)).toBeGreaterThanOrEqual(50)
  // The toast rides above the panel's Edit/Delete bar instead of covering it.
  const toastBox = await page.locator('#toast .toast').boundingBox()
  const barBox = await panel.locator('.panel__actions').boundingBox()
  expect((toastBox?.y ?? 0) + (toastBox?.height ?? 0)).toBeLessThanOrEqual((barBox?.y ?? 0) + 1)
  // Focus moved to Undo.
  await expect(page.locator('#toast [data-undo]')).toBeFocused()

  // A slot error from the old links is brought into view.
  await page.goto(`/map?wine=${wineId}&add=1&slot_error=Slot%20taken`)
  const err = page.locator('#add-error')
  await expect(err).toHaveText('Slot taken')
  await expect(err).toBeInViewport()

  // Escape closes the panel and focus returns to the list row.
  await page.keyboard.press('Escape')
  await expect(panel).toBeHidden()
})

test('the panel sheet has a grab bar that closes it; rotating re-syncs it', async ({ page }) => {
  const done = watchErrors(page)
  const rackId = await createRack(page, 'Grab rack', 2, 3)
  await addWine(page, { name: 'Grab Wine', rackId, slots: ['1,1'] })
  await expect(page.locator('#panel .panel')).toBeVisible()
  await page.goto('/map')
  const panel = page.locator('#panel')
  await page.locator('#wine-list .home__row', { hasText: 'Grab Wine' }).tap()
  await expect(panel).toBeVisible()
  await expect(panel).toHaveAttribute('role', 'dialog')
  await expect(page.locator('#map')).toHaveAttribute('inert', '')

  // Landscape (844px) is the desktop layout: nothing may stay inert.
  await page.setViewportSize({ width: 844, height: 390 })
  await expect(page.locator('#map')).not.toHaveAttribute('inert', '')
  await expect(page.locator('#list-pane')).not.toHaveAttribute('inert', '')
  await expect(panel).toHaveAttribute('role', 'region')
  // iPhone landscape is 390px tall: the map page must not scroll vertically.
  expect(await page.evaluate(() => document.documentElement.scrollHeight <= window.innerHeight)).toBe(true)
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('#map')).toHaveAttribute('inert', '')

  await page.waitForTimeout(400)
  const handle = panel.locator('.sheet__handle')
  const box = await handle.boundingBox()
  if (!box) throw new Error('no panel handle')
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x, y + 250, { steps: 8 })
  await page.mouse.up()
  await expect(panel).toBeHidden()
  await expect(page.locator('#map')).not.toHaveAttribute('inert', '')
  done()
})
