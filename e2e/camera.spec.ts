import { expect, test } from '@playwright/test'
import { watchErrors } from './helpers'

// The label camera on /wines/new, with Chromium's fake camera (a moving test
// pattern) and camera access granted without a prompt.
test.use({
  launchOptions: { args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'] },
  permissions: ['camera'],
})

// Records the fields of each posted form, as "name:filename" (uploads built
// from blobs don't show their body to Playwright).
const recordPosts = () => {
  const sent: string[][] = []
  ;(window as unknown as { sent: string[][] }).sent = sent
  const orig = window.fetch
  window.fetch = (input, init) => {
    if (init?.body instanceof FormData) {
      sent.push([...init.body.entries()].map(([k, v]) => (v instanceof File ? `${k}:${v.name}:${v.type}` : k)))
    }
    return orig(input, init)
  }
}
const sentFields = async (page: import('@playwright/test').Page) => {
  await page.waitForFunction(() => (window as unknown as { sent: string[][] }).sent.length > 0)
  return page.evaluate(() => (window as unknown as { sent: string[][] }).sent[0])
}

test('camera: front, back, and the scan starts by itself', async ({ page }) => {
  const done = watchErrors(page)
  await page.addInitScript(recordPosts)
  await page.goto('/wines/new')
  const shutter = page.locator('#camera-shutter')
  await expect(page.locator('#camera-kicker')).toHaveText('1 of 2')
  await expect(page.locator('#camera-title')).toHaveText('Front label')
  await expect(shutter).toBeEnabled()
  await expect(page.getByRole('link', { name: 'Type it in' })).toBeVisible()

  await shutter.click()
  await expect(page.locator('#camera-kicker')).toHaveText('2 of 2')
  await expect(shutter).toHaveAttribute('aria-label', 'Take the back photo')
  // Retake goes back to the front; the links follow the step.
  await page.getByRole('button', { name: 'Retake front' }).click()
  await expect(page.locator('#camera-kicker')).toHaveText('1 of 2')
  await expect(page.getByRole('link', { name: 'Pick from photos' })).toBeVisible()

  await shutter.click()
  await shutter.click()
  expect(await sentFields(page)).toEqual(['front:front.jpg:image/jpeg', 'back:back.jpg:image/jpeg', 'use_photos'])
  // The canned scan fills the form.
  await page.waitForURL(/\/wines\/new\/form\?scan=/, { timeout: 15_000 })
  await expect(page.locator('#name')).not.toHaveValue('')
  done()
})

test('camera: skipping the back sends the front alone', async ({ page }) => {
  const done = watchErrors(page)
  await page.addInitScript(recordPosts)
  await page.goto('/wines/new')
  await page.locator('#camera-shutter').click()
  await page.getByRole('button', { name: 'Skip the back' }).click()
  expect(await sentFields(page)).toEqual(['front:front.jpg:image/jpeg', 'use_photos'])
  await page.waitForURL(/\/wines\/(scan|new\/form)/, { timeout: 15_000 })
  done()
})

test('camera: refused access says so and keeps the other ways in', async ({ page }) => {
  const done = watchErrors(page)
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException('no', 'NotAllowedError'))
  })
  await page.goto('/wines/new')
  await expect(page.locator('#camera-off')).toContainText('Camera access is blocked')
  await expect(page.locator('#camera-shutter')).toBeDisabled()
  await page.getByRole('link', { name: 'Pick from photos' }).click()
  await expect(page).toHaveURL(/\/wines\/scan$/)
  done()
})
