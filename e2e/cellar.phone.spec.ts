import { expect, test } from '@playwright/test'
import { addFullWine, addWine, createRack, watchErrors } from './helpers'

const noPageScroll = (page: import('@playwright/test').Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('phone cellar: 4x7 fits, a 12x20 rack scrolls inside its card, row labels stay put', async ({ page }) => {
  const done = watchErrors(page)
  const small = await createRack(page, 'Phone 4x7', 4, 7)
  const big = await createRack(page, 'Phone 12x20', 12, 20)
  await page.goto('/cellar')

  expect(await noPageScroll(page)).toBe(true)
  const scroller = (id: number) => page.locator(`#rack-${id} .cellar-rack__scroll`)
  const fits = await scroller(small).evaluate((e) => e.scrollWidth <= e.clientWidth)
  expect(fits).toBe(true)
  const wide = await scroller(big).evaluate((e) => e.scrollWidth > e.clientWidth)
  expect(wide).toBe(true)

  // Circles are 40px; filter chips are 44px tall.
  const box = await page.locator(`#rack-${big} .slot`).first().boundingBox()
  expect(Math.round(box?.width ?? 0)).toBe(40)
  for (const chip of await page.locator('.cellar__filters .chip:visible').all()) {
    expect((await chip.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  }

  // Scroll the big rack sideways: the row labels stay at its left edge.
  const left = (sel: string) => page.locator(sel).first().evaluate((e) => e.getBoundingClientRect().left)
  const frame = await left(`#rack-${big} .cellar-rack__scroll`)
  await scroller(big).evaluate((e) => {
    e.scrollLeft = 300
  })
  await expect.poll(() => scroller(big).evaluate((e) => e.scrollLeft)).toBeGreaterThan(200)
  const label = await left(`#rack-${big} .rack-grid__axis--row`)
  expect(Math.abs(label - (frame + 1))).toBeLessThan(3)
  expect(await noPageScroll(page)).toBe(true)
  done()
})

test('phone cellar: bottle card sheet, filter card, move across racks', async ({ page }) => {
  const done = watchErrors(page)
  const a = await createRack(page, 'Phone rack A', 3, 4)
  const b = await createRack(page, 'Phone rack B', 2, 3)
  await addWine(page, { name: 'Phone Red', type: 'Red', rackId: a, slots: ['1,1'] })
  await addWine(page, { name: 'Phone White', type: 'White', rackId: a, slots: ['1,2'] })
  await addFullWine(page, 'Phone Full', a, [3, 4])
  await page.goto('/cellar')

  const rackA = page.locator(`#rack-${a}`)
  const rackB = page.locator(`#rack-${b}`)
  const detail = page.locator('#detail')
  const topbarClear = () =>
    page.locator('.topbar').evaluate((el) => {
      const r = el.getBoundingClientRect()
      const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)
      return r.top >= 0 && !!hit && el.contains(hit)
    })

  // Same colour whatever the wine.
  const bg = (sel: string) =>
    rackA.locator(sel).first().evaluate((e) => getComputedStyle(e).backgroundColor)
  expect(await bg('.slot[aria-label^="Phone Red"]')).toBe(await bg('.slot[aria-label^="Phone White"]'))

  // A type chip greys the other wine.
  await page.locator('.cellar__filters .chip', { hasText: /^White$/ }).tap()
  await expect(rackA.locator('.slot--off')).toHaveCount(2)
  await page.locator('.cellar__filters .chip', { hasText: /^White$/ }).tap()
  await expect(rackA.locator('.slot--off')).toHaveCount(0)

  // The filter card is on the page: a follow-up opens under its parent and
  // every chip in it is a 44px tap target.
  const filters = page.locator('#cellar-filters')
  await filters.getByRole('button', { name: 'Body', exact: true }).tap()
  await expect(filters.getByRole('slider', { name: 'Body target' })).toBeVisible()
  await filters.getByRole('button', { name: 'Meat', exact: true }).tap()
  await expect(filters.getByRole('button', { name: 'Lamb', exact: true })).toBeVisible()
  for (const chip of await filters.locator('.chip:visible').all()) {
    expect((await chip.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  }
  expect(await noPageScroll(page)).toBe(true)
  await page.getByRole('button', { name: 'Clear all' }).tap()
  await expect(filters.getByRole('slider', { name: 'Body target' })).toBeHidden()
  expect(await topbarClear()).toBe(true)

  // Bottle card is a bottom sheet; Close gives focus back to the circle.
  const red = rackA.locator('.slot[aria-label^="Phone Red"]')
  await red.tap()
  await expect(detail).toHaveClass(/is-open/)
  await expect(detail).toBeVisible()
  await expect(detail).toContainText('Phone Red')
  expect(await topbarClear()).toBe(true)
  // The selected circle is scrolled clear of the sheet.
  await expect
    .poll(async () => {
      const slot = await red.boundingBox()
      const box = await detail.boundingBox()
      return Math.round((box?.y ?? 0) - ((slot?.y ?? 0) + (slot?.height ?? 0)))
    })
    .toBeGreaterThanOrEqual(0)
  // The sheet settles inside the screen (it slides in, so poll).
  await expect
    .poll(async () => {
      const box = await detail.boundingBox()
      const height = page.viewportSize()?.height ?? 0
      return Math.round(height - ((box?.y ?? 0) + (box?.height ?? 0)))
    })
    .toBeGreaterThanOrEqual(0)
  await detail.getByRole('button', { name: 'Close' }).tap()
  await expect(detail).toBeHidden()
  await expect(red).toBeFocused()

  // Move across racks: the card steps aside, then any empty slot works.
  const white = rackA.locator('.slot[aria-label^="Phone White"]')
  await white.tap()
  await detail.getByRole('button', { name: 'Move', exact: true }).tap()
  await expect(detail).toBeHidden()
  await expect(page.locator('#move-bar')).toBeVisible()
  await rackB.locator('.slot--empty[aria-label$="Row 2 · slot 3"]').tap()
  await expect(rackB.locator('.slot[aria-label^="Phone White"]')).toHaveCount(1)
  await expect(rackA.locator('.slot--empty[aria-label$="Row 1 · slot 2"]')).toHaveCount(1)
  expect(await noPageScroll(page)).toBe(true)

  // An empty slot opens "Put a bottle here" in the sheet.
  await rackB.locator('.slot--empty').first().tap()
  await expect(detail).toBeVisible()
  await expect(detail).toContainText('Put a bottle here')
  await detail.getByRole('button', { name: 'Close' }).tap()
  await expect(detail).toBeHidden()
  done()
})

test('phone cellar: dragging a sheet handle down closes it; rotating re-syncs the open card', async ({ page }) => {
  const done = watchErrors(page)
  const a = await createRack(page, 'Drag rack', 3, 4)
  await addWine(page, { name: 'Drag Red', type: 'Red', rackId: a, slots: ['1,1'] })
  await page.goto('/cellar')
  const detail = page.locator('#detail')
  const handle = detail.locator('.sheet__handle')
  const racks = page.locator('#cellar-racks')
  // A sheet slides in over 220ms; measure the handle once it has settled.
  const settle = () => page.waitForTimeout(400)

  const dragDown = async () => {
    const box = await handle.boundingBox()
    if (!box) throw new Error('no handle')
    const x = box.x + box.width / 2
    const y = box.y + box.height / 2
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x, y + 200, { steps: 8 })
    await page.mouse.up()
  }

  // A short drag springs back; a long one closes the card.
  await page.locator('.slot[aria-label^="Drag Red"]').tap()
  await expect(detail).toHaveClass(/is-open/)
  await expect(racks).toHaveAttribute('inert', '')
  await settle()
  const box = await handle.boundingBox()
  if (!box) throw new Error('no handle')
  await page.mouse.move(box.x + box.width / 2, box.y + 20)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2, box.y + 40, { steps: 4 })
  await page.mouse.up()
  await expect(detail).toHaveClass(/is-open/)
  await dragDown()
  await expect(detail).not.toHaveClass(/is-open/)
  await expect(racks).not.toHaveAttribute('inert', '')

  // Landscape is 844px wide: the layout switches to desktop while the card is
  // open, so the racks must not stay inert and the card moves under its rack.
  await page.locator('.slot[aria-label^="Drag Red"]').tap()
  await expect(detail).toHaveClass(/is-open/)
  await expect(racks).toHaveAttribute('inert', '')
  await page.setViewportSize({ width: 844, height: 390 })
  await expect(racks).not.toHaveAttribute('inert', '')
  await expect(detail).not.toHaveAttribute('aria-hidden', 'true')
  await expect(detail).toHaveAttribute('role', 'region')
  await expect(page.locator(`#rack-${a} #detail`)).toHaveCount(1)
  // And back to portrait: the sheet covers the page again.
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(racks).toHaveAttribute('inert', '')
  await expect(detail).toHaveAttribute('role', 'dialog')
  await expect(page.locator('#cellar > #detail')).toHaveCount(1)
  done()
})
