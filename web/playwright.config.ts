import { defineConfig } from '@playwright/test'

const demo = process.env.SC_DEMO === '1'
const baseURL = 'http://127.0.0.1:4173'

export default defineConfig({
  testDir: './tests',
  use: {
    baseURL, channel: process.env.PW_CHANNEL,
    ...(demo && { headless: false, launchOptions: { slowMo: 300 } }),
  },
  webServer: {
    command: 'npm run dev -- --host 127.0.0.1 --port 4173 --strictPort',
    url: baseURL,
  },
})
