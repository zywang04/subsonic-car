import { setTimeout as pause } from 'node:timers/promises'
import { expect } from '@playwright/test'
import { preview } from '../preview.mjs'

const visible = process.env.SC_DEMO === '1'
await preview(async page => {
  if (process.env.SUBSONIC_BASE_URL || process.env.SUBSONIC_API_KEY_FILE || process.env.DATA_DIR) throw new Error('unexpected environment')
  const input = page.getByLabel('一次性配对码')
  expect(await input.evaluate(el => el.type === 'password' && /^\d{8}$/.test(el.value))).toBe(true)
  if (visible) await pause(1800)
  await page.getByRole('button', { name: '配对', exact: true }).click()
  const check = page.getByRole('button', { name: '检查音乐库' })
  await expect(check).toBeVisible()
  if (visible) await pause(1200)
  await check.click()
  await expect(page.getByRole('button', { name: /预览测试样本/ })).toBeVisible()
  expect(await page.locator('audio').evaluate(a => a.paused && !a.hasAttribute('src'))).toBe(true)
  const blocked = page.waitForResponse(r => new URL(r.url()).pathname === '/media/audio')
  await page.getByRole('button', { name: '播放', exact: true }).click()
  const response = await blocked
  expect(response.status()).toBe(409)
  expect(response.headers()['x-sc-audio-error']).toBe('audio_flac')
  await expect(page.getByRole('alert')).toContainText('转码失败')
  if (visible) await pause(1800)
  await page.close()
}, !visible)
