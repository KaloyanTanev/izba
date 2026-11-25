import os from 'node:os'
import path from 'node:path'
import { defineConfig, devices } from '@playwright/test'

const port = 18086
const dataDir = path.join(os.tmpdir(), 'izba-e2e')

// The app runs with a fresh data dir and the canned scan model: no AI key and
// no network. Run `go run ./cmd/assets` first (make e2e does).
export default defineConfig({
  testDir: 'e2e',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  use: { baseURL: `http://localhost:${port}`, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  // Desktop specs run on chromium; *.phone.spec.ts files run only on the
  // iPhone 13 WebKit project.
  projects: [
    { name: 'chromium', use: { browserName: 'chromium' }, testIgnore: /\.phone\.spec\.ts$/ },
    { name: 'phone', use: { ...devices['iPhone 13'] }, testMatch: /\.phone\.spec\.ts$/ },
  ],
  webServer: {
    command: `rm -rf ${dataDir} && go run ./cmd/izba serve --fake-scan`,
    env: {
      DATA_DIR: dataDir,
      LISTEN_ADDR: `:${port}`,
      AI_API_KEY: '',
      GEOCODER_URL: '',
    },
    url: `http://localhost:${port}/healthz`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
