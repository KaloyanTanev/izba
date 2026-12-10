import { deflateSync } from 'node:zlib'
import { expect, type Page, test } from '@playwright/test'

const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})
function crc32(buf: Buffer): number {
  let c = 0xffffffff
  for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
function chunk(type: string, data: Buffer): Buffer {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const body = Buffer.concat([Buffer.from(type), data])
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(body))
  return Buffer.concat([len, body, crc])
}

// A small solid-colour PNG for the label upload fields.
export function png(r = 128, g = 30, b = 60, size = 16): Buffer {
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0)
  ihdr.writeUInt32BE(size, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 2 // RGB
  const row = Buffer.concat([
    Buffer.from([0]),
    Buffer.from(Array.from({ length: size }, () => [r, g, b]).flat()),
  ])
  const raw = Buffer.concat(Array.from({ length: size }, () => row))
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

// Fails a test on any uncaught page error or failed local request, so a
// broken bundle shows up even when no assertion touches it.
export function watchErrors(page: Page): () => void {
  const errors: string[] = []
  const isPhone = test.info().project.name === 'phone'
  page.on('pageerror', (e) => {
    // WebKit reports a request aborted by navigation or a swapped DOM (map
    // worker blobs, lazy images) as an access-control error; it is noise
    // there. Chromium has no such noise, so any error fails a desktop test.
    if (isPhone && e.message.includes('due to access control checks')) return
    errors.push(`pageerror: ${e.message}`)
  })
  page.on('response', (r) => {
    const url = new URL(r.url())
    if (url.hostname === 'localhost' && r.status() >= 400) {
      errors.push(`${r.status()} ${url.pathname}`)
    }
  })
  return () => expect(errors).toEqual([])
}

export async function createRack(
  page: Page,
  name: string,
  rows: number,
  columns: number,
  staggered = false,
): Promise<number> {
  await page.goto('/cellar/racks/new')
  await page.locator('#name').fill(name)
  await page.getByLabel('Rows (1-30)').fill(String(rows))
  await page.getByLabel('Columns (1-30)').fill(String(columns))
  if (staggered) await page.getByRole('radio', { name: /^Staggered/ }).check()
  await page.getByRole('button', { name: 'Save' }).click()
  await page.waitForURL(/\/cellar$/)
  // Racks are listed in creation order, so the new one is the last.
  const last = page.locator('.cellar-rack').last()
  return Number(await last.getAttribute('data-rack-id'))
}

// Picks an option in a TomSelect widget by typing and pressing Enter.
export async function tomPick(page: Page, id: string, text: string) {
  const wrapper = page.locator(`#${id} + .ts-wrapper`)
  await wrapper.locator('.ts-control').click()
  await wrapper.locator('input').pressSequentially(text)
  await page.locator('.ts-dropdown .option', { hasText: text }).first().click()
  await expect(wrapper.locator('.item')).toContainText(text)
  // TomSelect refocuses its control a moment after a pick; let that settle,
  // then blur, or the dropdown re-opens over the next field and blocks clicks.
  await page.waitForTimeout(250)
  await wrapper.locator('input').evaluate((e) => (e as HTMLElement).blur())
  await page.mouse.move(0, 0)
  await expect(page.locator('.ts-wrapper.dropdown-active')).toHaveCount(0)
}

// Adds a wine by hand into the given slots of a rack.
/** Picks a wine form chip (colour, style or "made as") by its label. */
// Serves /cellar with only this rack, so the filter chips see exactly its
// bottles (other specs share the server).
export async function showOnlyRack(page: Page, id: number) {
  await page.route('**/cellar', async (route) => {
    const res = await route.fetch()
    const html = (await res.text()).replace(
      /(<script id="cellar-data" type="application\/json">)(.*?)(<\/script>)/s,
      (_, open, json, close) => {
        const data = JSON.parse(json)
        data.racks = data.racks.filter((r: { id: number }) => r.id === id)
        return open + JSON.stringify(data) + close
      },
    )
    await route.fulfill({ response: res, body: html })
  })
}

export async function pickChip(page: Page, label: string) {
  await page
    .locator('.choice-chip')
    .filter({ hasText: new RegExp(`^\\s*${label}\\s*$`) })
    .click()
}

/** Sets the wine form's Type: a colour, then a style and how it was made. */
export async function pickType(page: Page, colour: string, style?: string, subtype?: string) {
  await pickChip(page, colour)
  if (style) await pickChip(page, style)
  if (subtype) await pickChip(page, subtype)
}

export async function addWine(
  page: Page,
  opts: { name: string; type?: string; style?: string; subtype?: string; rackId: number; slots: string[]; year?: string; region?: string },
) {
  await page.goto('/wines/new/form')
  await page.locator('#name').fill(opts.name)
  await pickType(page, opts.type ?? 'Red', opts.style, opts.subtype)
  await tomPick(page, 'country', 'Bulgaria')
  if (opts.region) {
    await page.locator('summary', { hasText: 'Origin' }).click()
    await tomPick(page, 'pdo_region', opts.region)
  }
  if (opts.year) await page.locator('#year').fill(opts.year)
  await page.locator('summary', { hasText: 'Bottles' }).click()
  await page.locator('#slot-rack').selectOption(String(opts.rackId))
  for (const s of opts.slots) {
    await page.locator(`#slot-table [data-key="${s}"]`).click()
  }
  await page.getByRole('button', { name: 'Save' }).click()
}

/** Adds a red wine every Cellar filter can find (pairings, ageing, taste, a
 * drinking window), posting the wine form directly. A chip that would show
 * nothing is greyed out, so filter tests need one. */
// `extra` overrides form fields, e.g. { category: 'MS' } for a semi-sweet one.
export async function addFullWine(
  page: Page,
  name: string,
  rackId: number,
  slot: [number, number],
  country = 'BG',
  extra: Record<string, string> = {},
) {
  const year = new Date().getFullYear()
  const res = await page.request.post('/wines', {
    maxRedirects: 0,
    multipart: {
      name, size: '0.75', wine_type: 'RE', colour: 'red', country, category: 'DR',
      body: '3', acidity: '3', tannin: '3',
      barrel_months: '12', barrel_source: 'label', bottle_months: '12', bottle_source: 'label',
      drink_from: String(year - 1), drink_until: String(year + 5),
      pairing_lamb: 'great', pairing_lean_fish: 'good',
      rack: String(rackId), slots: JSON.stringify([slot]),
      ...extra,
    },
  })
  if (res.status() !== 303) {
    const html = await res.text()
    const errs = [...html.matchAll(/<p class="field-error"[^>]*>([^<]*)</g)].map((m) => m[1])
    throw new Error(`add ${name}: ${res.status()} ${errs.join('; ') || html.slice(0, 200)}`)
  }
}
