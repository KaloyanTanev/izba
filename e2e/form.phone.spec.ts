import { expect, test } from '@playwright/test'
import { createRack, pickType, png, tomPick, watchErrors } from './helpers'

const noPageScroll = (page: import('@playwright/test').Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)

test('phone form: 16px controls, no sideways scroll, submit bar stays reachable', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/new/form')
  // Open every section so every control counts.
  await page.locator('details').evaluateAll((ds) => {
    for (const d of ds) (d as HTMLDetailsElement).open = true
  })
  const small = await page
    .locator('input:not([type=hidden]):not([type=checkbox]):not([type=file]), select, textarea, .ts-control')
    .evaluateAll((els) =>
      els
        .filter((e) => (e as HTMLElement).offsetParent !== null)
        .map((e) => ({ id: e.id || e.className, size: parseFloat(getComputedStyle(e).fontSize) }))
        .filter((x) => x.size < 16),
    )
  expect(small).toEqual([])
  // Country (a TomSelect) wears the burgundy chevron of the other selects, not
  // TomSelect's grey triangle.
  const country = await page.locator('#country + .ts-wrapper .ts-control').evaluate((e) => ({
    image: getComputedStyle(e).backgroundImage,
    caret: getComputedStyle(e, '::after').display,
  }))
  expect(country.image).toContain('svg')
  expect(country.caret).toBe('none')
  // The photo inputs offer Take Photo and Photo Library, not camera-only.
  await expect(page.locator('input[type=file][accept="image/*"]')).not.toHaveCount(0)
  await expect(page.locator('input[type=file][capture]')).toHaveCount(0)
  // The search input inside a TomSelect is part of its .ts-control box.
  const short = await page
    .locator('input:not([type=hidden]):not([type=checkbox]):not([type=file]):not(.ts-control input), select, textarea, .ts-control')
    .evaluateAll((els) =>
      els
        .filter((e) => (e as HTMLElement).offsetParent !== null)
        .map((e) => ({ id: e.id || e.className, h: e.getBoundingClientRect().height }))
        .filter((x) => x.h < 43.5),
    )
  expect(short).toEqual([])
  expect(await noPageScroll(page)).toBe(true)

  // The Save button is on screen while the middle of the form is in view.
  await page.locator('#bottle_months').scrollIntoViewIfNeeded()
  await expect(page.getByRole('button', { name: 'Save' })).toBeInViewport()
  const bar = await page.locator('.form-bar').evaluate((e) => getComputedStyle(e).position)
  expect(bar).toBe('sticky')
  for (const el of await page.locator('.form-bar .btn').all()) {
    expect((await el.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  }

  // At the very end the bar does not cover the last field.
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
  const last = await page.locator('.wine-form details').last().boundingBox()
  const barBox = await page.locator('.form-bar').boundingBox()
  expect((last?.y ?? 0) + (last?.height ?? 0)).toBeLessThanOrEqual((barBox?.y ?? 0) + 1)
  done()
})

test('phone scan upload: two photo tiles, preview after picking', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/scan')
  // A plain image input offers both "Take Photo" and "Photo Library" on iOS;
  // capture would force the camera.
  await expect(page.locator('input[type=file][accept="image/*"]')).toHaveCount(2)
  await expect(page.locator('input[type=file][capture]')).toHaveCount(0)
  expect(await noPageScroll(page)).toBe(true)
  for (const tile of await page.locator('.scan-tile').all()) {
    expect((await tile.boundingBox())?.height).toBeGreaterThanOrEqual(88)
  }
  await page.locator('#front').setInputFiles({ name: 'f.png', mimeType: 'image/png', buffer: png() })
  await expect(page.locator('#front-preview')).toBeVisible()
  await expect(page.locator('#back-preview')).toBeHidden()
  const box = await page.locator('label[for=use_photos], .scan-use').boundingBox()
  expect(box?.height).toBeGreaterThanOrEqual(44)
  done()
})

test('phone label camera page and slot picker', async ({ page }) => {
  const done = watchErrors(page)
  // As tall as Brave's page area on an iPhone 13, between its two toolbars.
  await page.setViewportSize({ width: 390, height: 600 })
  await page.goto('/wines/new')
  // The square viewfinder, the shutter and both ways out fit the screen.
  const view = await page.locator('.camera__view').boundingBox()
  expect(view?.width).toBeGreaterThan(250)
  expect(Math.abs((view?.width ?? 0) - (view?.height ?? 0))).toBeLessThan(2)
  expect((await page.locator('#camera-shutter').boundingBox())?.height).toBeGreaterThanOrEqual(44)
  await expect(page.getByRole('link', { name: 'Type it in' })).toBeInViewport({ ratio: 1 })
  await expect(page.getByRole('link', { name: 'Pick from photos' })).toBeInViewport({ ratio: 1 })
  expect(await noPageScroll(page)).toBe(true)
  await page.setViewportSize({ width: 390, height: 664 })
  await createRack(page, 'Phone picker', 3, 4)
  await page.goto('/wines/new/form')
  await page.locator('summary', { hasText: 'Bottles' }).click()
  const cell = page.locator('#slot-table [data-key="1,1"]')
  expect((await cell.boundingBox())?.width).toBeGreaterThanOrEqual(40)
  expect(await noPageScroll(page)).toBe(true)
  done()
})

test('phone pairing chips cycle none, good, great and survive the save', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/new/form')
  await page.locator('#name').fill('Chip Wine')
  await pickType(page, 'Red')
  await tomPick(page, 'country', 'Bulgaria')
  await page.locator('summary', { hasText: 'Pairing' }).click()
  const lamb = page.locator('.pairing-chip[data-pairing=lamb]')
  expect((await lamb.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  await expect(lamb).toHaveAttribute('aria-pressed', 'false')
  await lamb.tap()
  await expect(lamb).toHaveAttribute('aria-label', 'Lamb: good')
  await lamb.tap()
  await expect(lamb).toHaveAttribute('aria-label', 'Lamb: great')
  await expect(page.locator('input[name=pairing_lamb]')).toHaveValue('great')
  await page.getByRole('button', { name: 'Save' }).tap()
  await expect(page).toHaveURL(/\/map\?wine=\d+/)
  await expect(page.locator('#panel .panel', { hasText: 'Great with' })).toContainText('Lamb')
  done()
})

test('phone photo tiles replace the native file inputs', async ({ page }) => {
  await page.goto('/wines/new/form')
  await page.locator('summary', { hasText: 'Photos' }).click()
  await expect(page.locator('.photo-field .scan-tile')).toHaveCount(4)
  await expect(page.getByText('Front label (close-up)')).toBeVisible()
  await page.locator('#photo_FR').setInputFiles({ name: 'f.png', mimeType: 'image/png', buffer: png() })
  await expect(page.locator('#photo_FR-preview')).toBeVisible()
})
