import os from 'node:os'
import path from 'node:path'
import { defineConfig } from '@playwright/test'

const port = 18087
const dataDir = path.join(os.tmpdir(), 'izba-screens')

// `make screens`: a throwaway app on its own port and data dir, seeded and
// screenshotted by screens.ts. Separate from playwright.config.ts so
// `make e2e` never runs it.
export default defineConfig({
  testDir: '.',
  testMatch: /screens\.ts$/,
  workers: 1,
  retries: 0,
  timeout: 300_000,
  reporter: [['list']],
  use: { baseURL: `http://localhost:${port}` },
  webServer: {
    command: `rm -rf ${dataDir} && go run ./cmd/izba serve --fake-scan`,
    cwd: '..',
    env: { DATA_DIR: dataDir, LISTEN_ADDR: `:${port}`, AI_API_KEY: '', GEOCODER_URL: '' },
    url: `http://localhost:${port}/healthz`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
