import { expect, test } from '@playwright/test'
import { createRack } from './helpers'

// Styles every page shares: hover is a bonus (never bare), chips are one
// size everywhere, and the muted text colour stays readable.
for (const path of ['/map', '/cellar', '/wines/new/form']) {
  test(`${path}: hover styles sit inside (hover: hover)`, async ({ page }) => {
    if (path === '/cellar') await createRack(page, 'Style rack', 2, 2)
    await page.goto(path)
    const bare = await page.evaluate(() => {
      const found: string[] = []
      for (const sheet of document.styleSheets) {
        let rules: CSSRuleList
        try {
          rules = sheet.cssRules
        } catch {
          continue
        }
        for (const rule of rules) {
          if (rule instanceof CSSStyleRule && /:hover/.test(rule.selectorText)) {
            found.push(rule.selectorText)
          }
        }
      }
      return found
    })
    // MapLibre and TomSelect ship their own sheets; ours never has a bare :hover.
    expect(bare.filter((s) => !/maplibre|ts-|plugin-/.test(s))).toEqual([])
  })
}

test('chips are 44px with the sans font on the map and the Cellar', async ({ page }) => {
  await createRack(page, 'Chip rack', 2, 2)
  for (const [path, sel] of [
    ['/map', '#type-chips .chip'],
    ['/cellar', '.cellar__filters .chip'],
  ]) {
    await page.goto(path)
    const chip = page.locator(sel).first()
    const style = await chip.evaluate((e) => {
      const s = getComputedStyle(e)
      return { h: e.getBoundingClientRect().height, font: s.fontFamily }
    })
    expect(style.h).toBeGreaterThanOrEqual(44)
    expect(style.font).toContain('apple-system')
  }
})

test('muted text is at least 4.5:1 on paper and on the raised card', async ({ page }) => {
  await page.goto('/map')
  const ratios = await page.evaluate(() => {
    const root = getComputedStyle(document.documentElement)
    const probe = document.createElement('i')
    document.body.append(probe)
    const rgb = (token: string) => {
      probe.style.color = root.getPropertyValue(token).trim()
      return getComputedStyle(probe).color.match(/\d+/g)?.slice(0, 3).map(Number) ?? [0, 0, 0]
    }
    const lum = ([r, g, b]: number[]) => {
      const f = (c: number) => ((c /= 255) <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
      return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
    }
    const ratio = (a: string, b: string) => {
      const [hi, lo] = [lum(rgb(a)), lum(rgb(b))].sort((x, y) => y - x)
      return (hi + 0.05) / (lo + 0.05)
    }
    return [ratio('--muted', '--paper'), ratio('--muted', '--paper-raised')]
  })
  for (const r of ratios) expect(r).toBeGreaterThanOrEqual(4.5)
})

test('the brand link is named, and the map search says what it searches', async ({ page }) => {
  await page.goto('/map')
  await expect(page.getByRole('link', { name: /Izba . menu/ })).toHaveCount(1)
  await expect(page.locator('#wine-search')).toHaveAttribute('placeholder', 'Search wines')
})

// The start menu and the map use the whole window; other pages sit in a
// centered column.
test('wide screen: full-width pages fill it, others are centered', async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 900 })
  for (const [path, full] of [['/', true], ['/map', true], ['/cellar', false], ['/wines/new/form', false]] as const) {
    await page.goto(path)
    const box = await page.locator('.main').boundingBox()
    if (!box) throw new Error(`no .main on ${path}`)
    if (full) {
      expect([box.x, box.width], path).toEqual([0, 1400])
    } else {
      expect(box.width, path).toBe(1140)
      expect(Math.abs(box.x - (1400 - box.x - box.width)), path).toBeLessThanOrEqual(1)
    }
  }
})
