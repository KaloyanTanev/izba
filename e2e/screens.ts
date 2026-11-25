// Seeds a fresh app over HTTP and saves full-page screenshots of every page
// into screens/, as an iPhone 13 (WebKit), an iPhone SE (WebKit) and a
// 1400x900 desktop (Chromium). Run with `make screens`; read the PNGs.
import fs from 'node:fs'
import path from 'node:path'
import { type Browser, chromium, devices, type Page, test, webkit } from '@playwright/test'
import { pickType, png } from './helpers'

const base = `http://localhost:18087`
const outDir = path.resolve(__dirname, '..', 'screens')

async function post(url: string, fields: Record<string, string>, photo?: Buffer) {
  const form = new FormData()
  for (const [k, v] of Object.entries(fields)) form.set(k, v)
  if (photo) form.set('photo_FR', new Blob([photo], { type: 'image/png' }), 'front.png')
  const res = await fetch(base + url, { method: 'POST', body: form, redirect: 'manual' })
  if (res.status !== 303) {
    const html = await res.text()
    const errs = [...html.matchAll(/<p class="field-error"[^>]*>([^<]*)</g)].map((m) => m[1])
    throw new Error(`POST ${url}: ${res.status} ${errs.join('; ')}`)
  }
}

async function seed() {
  await post('/cellar/racks', { name: 'Cellar wall', location: 'Basement', rows: '4', columns: '7' })
  await post('/cellar/racks', { name: 'Kitchen rack', rows: '2', columns: '6' })
  const bottles = (rack: number, ...s: [number, number][]) => ({ rack: String(rack), slots: JSON.stringify(s) })
  const wines: [Record<string, string>, Buffer | undefined][] = [
    [{ name: 'Mavrud Reserve', wine_type: 'RE', country: 'BG', year: '2019', location: '24.75,42.15', category: 'DR', pairing_lamb: 'great', barrel_months: '12', barrel_source: 'label', bottle_months: '12', bottle_source: 'label', ...bottles(1, [1, 1], [1, 2], [1, 3]) }, png(120, 30, 60, 64)],
    [{ name: 'Melnik 55', wine_type: 'RE', country: 'BG', year: '2020', location: '23.4,41.5', ...bottles(1, [2, 4]) }, png(90, 40, 40, 64)],
    [{ name: 'Bordeaux Superieur', wine_type: 'RE', country: 'FR', year: '2018', location: '-0.57,44.84', ...bottles(1, [3, 2], [3, 3]) }, png(60, 30, 80, 64)],
    [{ name: 'Sancerre Les Monts Damnes', wine_type: 'WH', country: 'FR', year: '2022', location: '2.84,47.33', ...bottles(2, [1, 1], [1, 2]) }, png(200, 190, 110, 64)],
    [{ name: 'Barolo', wine_type: 'RE', country: 'IT', year: '2016', location: '7.94,44.61', ...bottles(2, [2, 3]) }, png(110, 20, 30, 64)],
    [{ name: 'Prosecco Brut', wine_type: 'SP', colour: 'white', subtype: 'tank', country: 'IT', location: '12.0,45.9' }, undefined],
  ]
  for (const [fields, photo] of wines) await post('/wines', { size: '0.75', ...fields }, photo)
}

type Shot = { name: string; run: (page: Page, phone: boolean) => Promise<void> }

const go = (url: string) => async (page: Page) => {
  await page.goto(url)
}

// Submits a form the browser would block (required fields), so the server's
// 422 page renders.
const submitInvalid = (url: string, fill?: (page: Page) => Promise<void>) => async (page: Page) => {
  await page.goto(url)
  await fill?.(page)
  await page.evaluate(() => {
    const f = document.querySelector('main form, form[method="post"], form') as HTMLFormElement
    f.noValidate = true
    for (const el of f.querySelectorAll('[required]')) el.removeAttribute('required')
    f.requestSubmit()
  })
  await page.waitForLoadState('load')
}

const shots: Shot[] = [
  { name: 'home', run: go('/') },
  { name: 'map', run: go('/map') },
  { name: 'map-wine', run: go('/map?wine=1') },
  { name: 'cellar', run: go('/cellar') },
  {
    name: 'cellar-selected',
    run: async (page, phone) => {
      await page.goto('/cellar')
      const slot = page.locator('.slot[aria-label^="Mavrud"]').first()
      if (phone) await slot.tap()
      else await slot.click()
      await page.locator('#detail').waitFor({ state: 'visible' })
    },
  },
  {
    name: 'cellar-filters',
    run: async (page, phone) => {
      await page.goto('/cellar')
      const filters = page.locator('#cellar-filters')
      for (const name of [/Bulgaria/, 'Meat', 'Aged']) {
        const chip = filters.getByRole('button', { name, exact: typeof name === 'string' })
        if (phone) await chip.tap()
        else await chip.click()
      }
      await page.locator('.filter-status').waitFor({ state: 'visible' })
    },
  },
  { name: 'rack-new', run: go('/cellar/racks/new') },
  { name: 'rack-new-422', run: submitInvalid('/cellar/racks/new', (p) => p.locator('#rows').fill('99')) },
  { name: 'wines-new', run: go('/wines/new') },
  { name: 'wines-new-form', run: go('/wines/new/form') },
  {
    name: 'wines-new-form-type',
    run: async (page) => {
      await page.goto('/wines/new/form')
      await pickType(page, 'White', 'Dessert', 'Ice wine')
      await page.locator('#subtype-field').scrollIntoViewIfNeeded()
    },
  },
  { name: 'wines-new-form-422', run: submitInvalid('/wines/new/form') },
  { name: 'wines-scan', run: go('/wines/scan') },
]

async function shoot(browser: Browser, label: string, ctxOpts: Parameters<Browser['newContext']>[0], phone: boolean, only?: string[]) {
  const context = await browser.newContext({ ...ctxOpts, baseURL: base })
  // Map tiles (proxied under /tiles) and fonts are remote; fail them fast
  // instead of waiting, unless SCREENS_TILES is set (for the README shots).
  if (!process.env.SCREENS_TILES) {
    await context.route((u) => u.hostname !== 'localhost' || u.pathname.startsWith('/tiles/'), (r) => r.abort())
  }
  for (const s of shots) {
    if (only && !only.includes(s.name)) continue
    const page = await context.newPage()
    page.on('pageerror', (e) => console.log(`  [${label}/${s.name}] pageerror: ${e.message}`))
    await s.run(page, phone)
    await page.waitForTimeout(s.name.startsWith('map') ? (process.env.SCREENS_TILES ? 5000 : 1500) : 400)
    const file = path.join(outDir, `${label}-${s.name}.png`)
    // Sheets are fixed to the viewport, so shoot the screen, not the page.
    await page.screenshot({ path: file, fullPage: !/selected|map-wine|form-type/.test(s.name) })
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
    if (overflow > 0) console.log(`  [${label}/${s.name}] page scrolls sideways by ${overflow}px`)
    if (phone) {
      // Tap targets under 44px (hit area, so a label's box counts for its input).
      const small = await page.evaluate(() =>
        [...document.querySelectorAll('a[href], button, select, input:not([type=hidden]), summary, .slot, .slots__slot')]
          .map((el) => ({ el, r: el.getBoundingClientRect() }))
          .filter(({ el, r }) => r.width > 0 && r.height > 0 && (r.height < 44 || r.width < 44) && !el.closest('label') && getComputedStyle(el).visibility !== 'hidden' && !el.closest('.ts-wrapper, [hidden]'))
          .filter(({ el }) => !el.matches('.slot, .slots__slot'))
          .map(({ el, r }) => `${el.tagName.toLowerCase()}${el.className ? `.${String(el.className).split(' ')[0]}` : ''} "${(el.textContent || '').trim().slice(0, 20)}" ${Math.round(r.width)}x${Math.round(r.height)}`),
      )
      for (const m of small) console.log(`  [${label}/${s.name}] small target: ${m}`)
    }
    await page.close()
  }
  await context.close()
}

test('screenshots', async () => {
  fs.rmSync(outDir, { recursive: true, force: true })
  fs.mkdirSync(outDir, { recursive: true })
  await seed()
  const wk = await webkit.launch()
  const cr = await chromium.launch()
  try {
    await shoot(wk, 'phone', { ...devices['iPhone 13'] }, true)
    await shoot(cr, 'desktop', { viewport: { width: 1400, height: 900 } }, false)
    await shoot(wk, 'se', { ...devices['iPhone SE'] }, true, ['home', 'map', 'cellar', 'wines-new-form'])
  } finally {
    await wk.close()
    await cr.close()
  }
})
