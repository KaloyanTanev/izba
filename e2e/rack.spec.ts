import { expect, test } from '@playwright/test'
import { addFullWine, addWine, createRack, pickChip, pickType, showOnlyRack, watchErrors } from './helpers'

// The Cellar page on desktop. Specs share one server, so every selector is
// scoped to the racks the test made.

test('cellar: two racks, shared filter, same-coloured circles, card actions, put here and move across racks', async ({ page }) => {
  const done = watchErrors(page)
  const a = await createRack(page, 'Desk rack A', 3, 4)
  const b = await createRack(page, 'Desk rack B', 2, 3)
  await addWine(page, { name: 'Desk Red', type: 'Red', rackId: a, slots: ['1,1', '1,2'] })
  await addWine(page, { name: 'Desk White', type: 'White', rackId: a, slots: ['2,1'] })
  await addWine(page, { name: 'Desk Red B', type: 'Red', rackId: b, slots: ['1,1'] })
  await page.goto('/cellar')

  const rackA = page.locator(`#rack-${a}`)
  const rackB = page.locator(`#rack-${b}`)
  await expect(rackA.locator('h2')).toHaveText('Desk rack A')
  await expect(rackB.locator('h2')).toHaveText('Desk rack B')
  // Creation order: A comes first in reading order (above, or to the left
  // when narrow racks sit side by side).
  const [boxA, boxB] = [await rackA.boundingBox(), await rackB.boundingBox()]
  if (!boxA || !boxB) throw new Error('no rack box')
  expect(boxA.y < boxB.y || (boxA.y === boxB.y && boxA.x < boxB.x)).toBe(true)
  await expect(rackA.locator('.slot:not(.slot--empty)')).toHaveCount(3)
  await expect(rackA.locator('.slot--empty')).toHaveCount(9)
  await expect(rackB.locator('.slot:not(.slot--empty)')).toHaveCount(1)
  await expect(rackB.locator('.slot--empty')).toHaveCount(5)
  await expect(rackA.locator('.cellar-rack__caption')).toContainText('3 of 12 · 3 rows × 4')

  // A red and a white wine: the circles share one computed colour.
  const bg = (sel: string) =>
    rackA.locator(sel).first().evaluate((e) => getComputedStyle(e).backgroundColor)
  const red = await bg('.slot[aria-label^="Desk Red"]')
  const white = await bg('.slot[aria-label^="Desk White"]')
  expect(red).toBe(white)
  expect(red).toBe('rgb(90, 58, 46)')

  // One type chip greys non-matching slots in both racks; Clear all resets.
  const whiteChip = page.locator('.cellar__filters .chip', { hasText: /^White$/ })
  await whiteChip.click()
  await expect(rackA.locator('.slot--off')).toHaveCount(2)
  await expect(rackB.locator('.slot--off')).toHaveCount(1)
  await expect(page.locator('.filter-status')).toContainText(/\d+ of \d+ bottles/)
  await page.getByRole('button', { name: 'Clear all' }).click()
  await expect(whiteChip).toHaveAttribute('aria-pressed', 'false')
  await expect(rackA.locator('.slot--off')).toHaveCount(0)
  await expect(rackB.locator('.slot--off')).toHaveCount(0)
  await expect(page.locator('.filter-status')).toBeHidden()

  // Click a bottle: the card shows under its rack, Drank it offers Undo.
  const bottles = rackA.locator('.slot:not(.slot--empty)')
  await rackA.locator('.slot[aria-label^="Desk White"]').click()
  await expect(rackA.locator('#detail')).toContainText('Desk White')
  await expect(rackA.locator('#detail .btn', { hasText: 'View wine' })).toHaveAttribute('href', /\/map\?wine=\d+/)
  await page.getByRole('button', { name: 'Drank it' }).click()
  await expect(page.locator('#toast .toast')).toBeVisible()
  await expect(bottles).toHaveCount(2)
  await page.locator('#toast').getByRole('button', { name: 'Undo' }).click()
  await expect(bottles).toHaveCount(3)

  // Move the white bottle from rack A to a free slot in rack B.
  await rackA.locator('.slot[aria-label^="Desk White"]').click()
  await page.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.locator('#move-bar')).toBeVisible()
  await rackB.locator('.slot--empty[aria-label$="Row 2 · slot 3"]').click()
  await expect(rackB.locator('.slot[aria-label$="Desk rack B, Row 2 · slot 3"]')).toHaveCount(1)
  await expect(rackA.locator('.slot[aria-label^="Desk White"]')).toHaveCount(0)
  await expect(rackA.locator('.slot--empty[aria-label$="Row 2 · slot 1"]')).toHaveCount(1)
  await expect(page.locator('#move-bar')).toBeHidden()
  await expect(page.locator('#toast .toast')).toBeVisible()

  // Put a bottle in an empty slot of rack B.
  await rackB.locator('.slot--empty').first().click()
  await expect(page.getByText('Put a bottle here')).toBeVisible()
  await page.locator('.put__results button', { hasText: 'Desk Red B' }).click()
  await expect(rackB.locator('.slot:not(.slot--empty)')).toHaveCount(3)
  // Focus lands on the circle that was just filled.
  await expect(rackB.locator('.slot:not(.slot--empty):focus')).toHaveCount(1)
  done()
})

test('old rack URLs land on the cellar', async ({ page }) => {
  const done = watchErrors(page)
  const id = await createRack(page, 'Old link rack', 2, 2)
  await page.goto('/racks')
  await expect(page).toHaveURL(/\/cellar$/)
  await page.goto(`/racks/${id}`)
  await expect(page).toHaveURL(new RegExp(`/cellar#rack-${id}$`))
  await page.goto(`/racks/${id}/edit`)
  await expect(page).toHaveURL(new RegExp(`/cellar/racks/${id}/edit$`))
  await expect(page.locator('#name')).toHaveValue('Old link rack')
  done()
})

test('cellar: follow-ups open under their parent; controls have distinct names', async ({ page }) => {
  const done = watchErrors(page)
  const rack = await createRack(page, 'Names rack', 2, 2)
  await addFullWine(page, 'Names Red', rack, [1, 1])
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const chip = (name: string | RegExp) => filters.getByRole('button', { name, exact: typeof name === 'string' })

  // Food: a group opens its foods; two units bring "Match any / all".
  await expect(chip('Lamb')).toBeHidden()
  await chip('Meat').click()
  await expect(filters.getByText('Kinds of meat (optional)')).toBeVisible()
  await expect(chip('Lamb')).toBeVisible()
  // The foods open right under Meat, before the next group's chip.
  const top = async (name: string) => (await chip(name).boundingBox())?.y ?? -1
  expect(await top('Lamb')).toBeGreaterThan(await top('Meat'))
  expect(await top('Fish')).toBeGreaterThan(await top('Lamb'))
  await expect(chip('any of them')).toBeHidden()
  await chip('Fish').click()
  await expect(chip('any of them')).toHaveAttribute('aria-pressed', 'true')
  await chip('Meat').click()
  await expect(chip('Lamb')).toBeHidden()

  // Aging: Aged opens the two "at least" sliders.
  const barrel = filters.getByRole('slider', { name: 'At least this long in the barrel' })
  await expect(barrel).toBeHidden()
  await chip('Aged').click()
  await expect(barrel).toHaveAttribute('aria-valuetext', 'any')
  await barrel.press('ArrowRight')
  await expect(barrel).toHaveAttribute('aria-valuetext', '3 mo')

  // Taste: a picked scale shows its own slider only.
  await chip('Body').click()
  await expect(filters.getByRole('slider', { name: 'Body target' })).toHaveAttribute('aria-valuetext', '3/5')
  await expect(filters.getByRole('slider', { name: 'Acidity target' })).toBeHidden()

  await page.getByRole('button', { name: 'Clear all' }).click()
  await expect(barrel).toBeHidden()
  await expect(filters.getByRole('slider', { name: 'Body target' })).toBeHidden()
  done()
})

test('cellar: a picked country offers its regions', async ({ page }) => {
  const done = watchErrors(page)
  const rack = await createRack(page, 'Region rack', 2, 2)
  await addWine(page, { name: 'Region Struma', rackId: rack, slots: ['1,1'], region: 'Dolinata na Struma' })
  await addWine(page, { name: 'Region Asen', rackId: rack, slots: ['1,2'], region: 'Asenovgrad' })
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const rackEl = page.locator(`#rack-${rack}`)
  const struma = filters.getByRole('button', { name: 'Dolinata na Struma' })
  await expect(struma).toBeHidden()
  await filters.getByRole('button', { name: /Bulgaria/ }).click()
  await expect(filters.getByText('Regions in Bulgaria (optional)')).toBeVisible()
  await expect(rackEl.locator('.slot--off')).toHaveCount(0)
  await struma.click()
  await expect(rackEl.locator('.slot--off')).toHaveCount(1)
  await expect(rackEl.locator('.slot[aria-label^="Region Asen"]')).toHaveClass(/slot--off/)
  // Unpicking the country drops its regions too.
  await filters.getByRole('button', { name: /Bulgaria/ }).click()
  await expect(struma).toBeHidden()
  await filters.getByRole('button', { name: /Bulgaria/ }).click()
  await expect(struma).toHaveAttribute('aria-pressed', 'false')
  done()
})

test('sub-types: the form offers the chosen colour and style\'s; the Cellar narrows a type by them', async ({ page }) => {
  const done = watchErrors(page)
  await page.goto('/wines/new/form')
  const field = page.locator('#subtype-field')
  const made = field.locator('.choice-chip:visible')
  await expect(field).toBeHidden()
  await pickType(page, 'White', 'Dessert')
  await expect(made).toHaveText(['Late harvest', 'Ice wine', 'Dried grape'])
  await pickChip(page, 'Ice wine')
  await pickType(page, 'Rosé', 'Still')
  await expect(made).toHaveText(['Classic', 'Clairet'])
  // Ice wine went with Dessert; a rosé is classic unless picked otherwise.
  await expect(page.locator('input[name=subtype]:checked')).toHaveValue('classic')
  await pickChip(page, 'Clairet')
  await pickType(page, 'Rosé', 'Still')
  await expect(page.locator('input[name=subtype]:checked')).toHaveValue('clairet')
  await pickType(page, 'Red')
  await expect(field).toBeHidden()

  const rack = await createRack(page, 'Fizz rack', 2, 2)
  await addWine(page, { name: 'Fizz Petnat', type: 'Orange', style: 'Sparkling', subtype: 'Pét-nat', rackId: rack, slots: ['1,1'] })
  await addWine(page, { name: 'Fizz Tank', type: 'White', style: 'Sparkling', subtype: 'Tank method', rackId: rack, slots: ['1,2'] })
  await addWine(page, { name: 'Sweet Red', type: 'Red', style: 'Dessert', subtype: 'Dried grape', rackId: rack, slots: ['2,1'] })
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const rackEl = page.locator(`#rack-${rack}`)
  const slot = (name: string) => rackEl.locator(`.slot[aria-label^="${name}"]`)
  const petnat = filters.getByRole('button', { name: 'Pét-nat' })
  await expect(petnat).toBeHidden()
  await filters.getByRole('button', { name: 'Sparkling', exact: true }).click()
  await expect(filters.getByText('Kinds of sparkling (optional)')).toBeVisible()
  await expect(slot('Sweet Red')).toHaveClass(/slot--off/)
  await expect(slot('Fizz Tank')).not.toHaveClass(/slot--off/)
  await petnat.click()
  await expect(slot('Fizz Tank')).toHaveClass(/slot--off/)
  await expect(slot('Fizz Petnat')).not.toHaveClass(/slot--off/)

  // Red + Dessert: the red dessert wine only.
  await page.getByRole('button', { name: 'Clear all' }).click()
  await filters.getByRole('button', { name: 'Red', exact: true }).click()
  await filters.getByRole('button', { name: 'Dessert', exact: true }).click()
  await expect(rackEl.locator('.slot--off')).toHaveCount(2)
  await expect(slot('Sweet Red')).not.toHaveClass(/slot--off/)
  done()
})

test('cellar: a filter that hides the picked bottle unpicks it; one that keeps it does not', async ({ page }) => {
  const done = watchErrors(page)
  const rack = await createRack(page, 'Pick rack', 2, 2)
  await addWine(page, { name: 'Pick Red', type: 'Red', rackId: rack, slots: ['1,1'] })
  await addWine(page, { name: 'Pick White', type: 'White', rackId: rack, slots: ['1,2'] })
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const chip = (name: string) => filters.getByRole('button', { name, exact: true })
  const red = page.locator(`#rack-${rack} .slot[aria-label^="Pick Red"]`)
  const card = page.locator('#detail')

  await chip('Red').click()
  await red.click()
  await expect(card).toContainText('Pick Red')
  // Red + Bulgaria still matches it: the pick stays.
  await filters.getByRole('button', { name: /Bulgaria/ }).click()
  await expect(red).toHaveAttribute('aria-pressed', 'true')
  await expect(card).toContainText('Pick Red')
  // White hides it: the ring and the card go.
  await chip('Red').click()
  await chip('White').click()
  await expect(red).toHaveAttribute('aria-pressed', 'false')
  await expect(card).toBeHidden()
  done()
})

test('cellar: a country filter is dropped when its chip disappears after a refresh', async ({ page }) => {
  const done = watchErrors(page)
  const rack = await createRack(page, 'Prune rack', 2, 2)
  await addWine(page, { name: 'Prune Red', type: 'Red', rackId: rack, slots: ['1,1', '1,2'] })
  await page.goto('/cellar')
  const country = page.locator('.cellar__filters .chip', { hasText: 'Bulgaria' })
  await country.click()
  await expect(country).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('#cellar-matches')).toBeVisible()

  // From now on the server "has no Bulgarian bottles": the chip is gone.
  await page.route('**/cellar/payload.json', async (route) => {
    const res = await route.fetch()
    const data = await res.json()
    for (const r of data.racks) r.bottles = r.bottles.filter((b: { country: string }) => b.country !== 'BG')
    await route.fulfill({ response: res, json: data })
  })
  await page.locator('.slot[aria-label^="Prune Red"]').first().click()
  await page.getByRole('button', { name: 'Drank it' }).click()
  await expect(page.locator('.cellar__filters .chip', { hasText: 'Bulgaria' })).toHaveCount(0)
  // Nothing is filtering any more: no greyed circles, no match list.
  await expect(page.locator('.slot--off')).toHaveCount(0)
  await expect(page.locator('#cellar-matches')).toBeHidden()
  await expect(page.locator('.filter-status')).toBeHidden()
  done()
})

test('cellar: a staggered rack has short rows sitting in the gaps', async ({ page }) => {
  const done = watchErrors(page)
  // 4 rows × 3 from the top: 2, 3, 2, 3 slots (the bottom row is full).
  const id = await createRack(page, 'Stagger rack', 4, 3, true)

  await page.goto('/wines/new/form')
  await page.locator('summary', { hasText: 'Bottles' }).click()
  await page.locator('#slot-rack').selectOption(String(id))
  await expect(page.locator('#slot-table .slots__slot')).toHaveCount(10)
  await expect(page.locator('#slot-table [data-key="1,3"]')).toHaveCount(0)
  await expect(page.locator('#slot-table .slots__row--short')).toHaveCount(2)

  await addWine(page, { name: 'Stagger Red', rackId: id, slots: ['1,2', '2,3'] })
  await page.goto('/cellar')
  const rack = page.locator(`#rack-${id}`)
  await expect(rack.locator('.slot')).toHaveCount(10)
  await expect(rack.locator('.cellar-rack__caption')).toContainText('2 of 10 · 4 rows × 3, staggered')
  // A short row starts half a slot right of the full row below it.
  const x = async (row: number) => (await rack.locator(`[data-key="e${id}-${row}-1"]`).boundingBox())?.x ?? 0
  const [short, full] = [await x(1), await x(2)]
  expect(short - full).toBeGreaterThan(15)
  expect(short - full).toBeLessThan(30)

  // The edit form keeps the choice, and the rack can go back to plain rows.
  await page.goto(`/cellar/racks/${id}/edit`)
  await expect(page.getByRole('radio', { name: /^Staggered/ })).toBeChecked()
  await page.getByRole('radio', { name: 'All the same length' }).check()
  await page.getByRole('button', { name: 'Save' }).click()
  await page.waitForURL(/\/cellar$/)
  await expect(rack.locator('.slot')).toHaveCount(12)
  done()
})

test('cellar: chips that would show nothing are greyed out', async ({ page }) => {
  const done = watchErrors(page)
  const id = await createRack(page, 'Grey rack', 2, 3)
  await addFullWine(page, 'Grey Red', id, [1, 1], 'FR')
  await addWine(page, { name: 'Grey White', type: 'White', rackId: id, slots: ['1,2'] })
  await showOnlyRack(page, id)
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const chip = (name: string) => filters.getByRole('button', { name, exact: true })

  for (const name of ['Red', 'White', 'Meat', 'Aged', 'Ready to drink', 'Body']) {
    await expect(chip(name), name).toBeEnabled()
  }
  for (const name of ['Rosé', 'Sparkling', 'Cheese']) {
    await expect(chip(name), name).toBeDisabled()
  }

  // With White picked, only the white bottle is left to narrow: it has no
  // pairings, ageing or taste, and no wine is both white and red.
  await chip('White').click()
  for (const name of ['Red', 'Meat', 'Aged', 'Ready to drink', 'Body']) {
    await expect(chip(name), name).toBeDisabled()
  }
  await chip('White').click()
  await expect(chip('Red')).toBeEnabled()
  await expect(chip('Meat')).toBeEnabled()

  // A picked chip stays tappable even when the others leave it nothing.
  await chip('Meat').click()
  await expect(chip('White')).toBeDisabled()
  await expect(chip('Meat')).toBeEnabled()
  await chip('Meat').click()
  await expect(chip('White')).toBeEnabled()

  // Chips in one line are judged on their own: with France and Meat picked,
  // Bulgaria greys out (its only bottle pairs with nothing), although
  // France-or-Bulgaria with meat would still show the French red.
  const country = (name: string) => filters.getByRole('button', { name: new RegExp(name) })
  await country('France').click()
  await chip('Meat').click()
  await expect(country('Bulgaria')).toBeDisabled()
  await chip('Meat').click()
  await expect(country('Bulgaria')).toBeEnabled()
  done()
})

test('cellar: sweetness chips narrow by sweetness; the type label names it', async ({ page }) => {
  const done = watchErrors(page)
  const id = await createRack(page, 'Sweet rack', 2, 3)
  await addFullWine(page, 'Dry Red', id, [1, 1])
  await addFullWine(page, 'Semi White', id, [1, 2], 'BG', { wine_type: 'WH', colour: 'white', category: 'MS' })
  await showOnlyRack(page, id)
  await page.goto('/cellar')
  const filters = page.locator('#cellar-filters')
  const chip = (name: string) => filters.getByRole('button', { name, exact: true })

  await expect(chip('Dry')).toBeEnabled()
  await expect(chip('Semi-sweet')).toBeEnabled()
  await expect(chip('Semi-dry')).toBeDisabled()
  await expect(chip('Sweet')).toBeDisabled()
  // Sweetness has its own chips now, not a taste slider.
  await expect(chip('Sweetness')).toHaveCount(0)

  await chip('Semi-sweet').click()
  const matches = page.locator('.cellar__match')
  await expect(matches).toHaveCount(1)
  await expect(matches.first()).toContainText('Semi White')
  await expect(matches.first()).toContainText('White · Semi-sweet')
  // A wine has one sweetness, and no semi-sweet wine is red.
  await expect(chip('Dry')).toBeDisabled()
  await expect(chip('Red')).toBeDisabled()
  await expect(chip('White')).toBeEnabled()

  await page.goto('/map')
  await expect(page.locator('.home__row', { hasText: 'Semi White' })).toContainText('White · Semi-sweet')
  await expect(page.locator('.home__row', { hasText: 'Dry Red' })).toContainText('Red')
  await expect(page.locator('.home__row', { hasText: 'Dry Red' })).not.toContainText('Dry ·')
  done()
})
