// Invoked by TestBrowserPairing with an isolated Go TLS server and private DATA_DIR.
import { execFileSync } from 'node:child_process'
import { setTimeout as pause } from 'node:timers/promises'
import { chromium, expect } from '@playwright/test'
import { exercisePlayer, exerciseEndings } from './player.mjs'
import { exerciseResume, exerciseNativeResume } from './resume.mjs'
import { exerciseObservations, exerciseStorageFallback } from './observations.mjs'

const [origin, pin] = process.argv.slice(2)
if (!/^https:\/\/127\.0\.0\.1:\d+$/.test(origin) || !pin || !process.env.DATA_DIR?.startsWith('/tmp/sc-browser-')) {
  throw new Error('Run via make check with the isolated test server')
}
function cli(...args) {
  return execFileSync('../bin/subsonic-car', args, { encoding: 'utf8' })
}
function issue() {
  const code = cli('pair').match(/[0-9]{8}/)?.[0]
  if (!code) throw new Error('CLI did not issue a code')
  return code
}
const demo = process.env.SC_DEMO === '1'
const browser = await chromium.launch({
  headless: !demo,
  slowMo: demo ? 300 : 0,
  channel: process.env.PW_CHANNEL || undefined,
  // Trust only httptest's key in this short-lived browser. Never change OS trust.
  args: [`--ignore-certificate-errors-spki-list=${pin}`],
})
try {
  const context = await browser.newContext({ viewport: { width: 960, height: 540 } })
  const page = await context.newPage()
  const input = page.getByLabel('一次性配对码')
  // Keep artificial delays and screenshots out of regular regression runs.
  async function show(name, label, target = page) {
    if (!demo) return
    console.log(`演示：${label}`)
    await target.screenshot({
      path: `test-results/demo/${name}.png`, fullPage: true,
      mask: [target.getByText(/^设备 ID · /)], maskColor: '#8995a5',
    })
    await pause(2500)
  }
  const submit = page.getByRole('button', { name: '配对', exact: true })
  const paired = page.getByRole('heading', { name: '本机已配对' })
  const status = page.getByRole('status')
  const check = page.getByRole('button', { name: '检查音乐库' })
  const choose = page.getByRole('button', { name: '重新选曲' })
  const tracks = page.getByRole('list', { name: '测试曲目' })
  let checks = 0
  page.on('request', request => {
    if (request.url() === `${origin}/api/library/check`) checks++
  })
  const errors = []
  page.on('pageerror', () => errors.push('page error'))
  page.setDefaultTimeout(5000)
  await page.goto(origin)
  await expect(input).toBeVisible()
  await expect(check).toHaveCount(0)
  if (demo) await page.bringToFront()
  await show('01-pair', '未配对设备与车机环境检测')
  for (const [width, height] of [[360, 640], [960, 320], [960, 540]]) {
    await page.setViewportSize({ width, height })
    await expect(input).toBeInViewport({ ratio: 1 })
    await expect(submit).toBeInViewport({ ratio: 1 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
  }
  async function pair(code) {
    await input.fill(code)
    await submit.click()
  }
  await pair('1')
  await expect(status).toContainText('请输入 8 位')
  const old = issue()
  const current = issue()
  await pair(old)
  await expect(status).toContainText('错误或已失效')
  await expect(input).toBeEmpty()
  await pair(current)
  await expect(paired).toBeVisible()
  expect(await page.evaluate(() => document.cookie === '' && localStorage.length === 0 && sessionStorage.length === 0)).toBe(true)
  const id = cli('devices').match(/[a-f0-9]{16}/)?.[0]
  if (!id) throw new Error('Missing paired device')
  await page.reload()
  await expect(paired).toBeVisible()
  await expect(page.getByText(`设备 ID · ${id}`)).toBeVisible()
  expect(checks).toBe(0)
  await show('02-paired', '刷新后保留设备授权')
  await check.click()
  await expect(status).toContainText('转码偏移：已声明 · 转码决策：未声明')
  await expect(tracks.getByRole('listitem')).toHaveCount(3)
  await expect(tracks).toContainText('FLAC · 3:25')
  if (demo) await tracks.scrollIntoViewIfNeeded()
  await show('03-samples', '模拟音乐库与三首测试曲目')
  await page.setViewportSize({ width: 360, height: 640 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.setViewportSize({ width: 960, height: 540 })
  await exercisePlayer(page, show)
  await exerciseResume(page, show)
  await exerciseObservations(page, show)
  // The next two checks exercise protocol error 44 (HTTP 200) and an empty batch.
  await choose.click()
  await expect(status).toContainText('检查音乐库配置')
  await expect(status).not.toContainText('private-upstream-message')
  await show('04-error', '上游认证异常不影响设备授权')
  await expect(tracks).toHaveCount(0)
  await expect(paired).toBeVisible()
  await check.click()
  await expect(page.getByText(/本批未找到可用曲目/)).toBeVisible()
  cli('revoke', id)
  await choose.click()
  await expect(status).toContainText('重新配对')
  await show('05-revoked', '已撤销设备需要重新配对')
  await expect(choose).toHaveCount(0)
  await page.reload()
  await expect(input).toBeVisible()
  await pair(current)
  await expect(status).toContainText('错误或已失效')
  await pair(issue())
  await expect(paired).toBeVisible()
  await check.click()
  await expect(tracks).toBeVisible()
  await exerciseEndings(page, show)
  await exerciseNativeResume(page)
  await exerciseStorageFallback(page)
  await check.click()
  await expect(tracks).toBeVisible()
  await page.getByRole('button', { name: '解绑本机' }).click()
  await page.getByRole('button', { name: '取消' }).click()
  await expect(paired).toBeVisible()
  await page.getByRole('button', { name: '解绑本机' }).click()
  await page.getByRole('button', { name: '确认解绑' }).click()
  await expect(status).toContainText('已解除')
  await expect.poll(() => page.evaluate(() => new Promise((resolve, reject) => {
    const request = indexedDB.open('subsonic-car-m0')
    request.onerror = () => reject()
    request.onsuccess = () => {
      const db = request.result
      const count = db.transaction('samples').objectStore('samples').count()
      count.onsuccess = () => { db.close(); resolve(count.result) }
      count.onerror = () => reject()
    }
  }))).toBe(0)
  await show('06-logout', '本机解绑并清理测试曲目')
  await expect(tracks).toHaveCount(0)
  await expect(check).toHaveCount(0)
  expect(/[a-f0-9]{16}/.test(cli('devices'))).toBe(false)
  await page.reload()
  await expect(input).toBeVisible()
  expect((await page.context().cookies()).length).toBe(0)
  await page.route('**/api/session', route => route.fulfill({ status: 503 }))
  await page.reload()
  await expect(page.getByText('暂时无法连接授权服务')).toBeVisible()
  await page.unroute('**/api/session')
  await page.getByRole('button', { name: '重试' }).click()
  await expect(input).toBeVisible()
  expect(errors).toHaveLength(0)
} finally {
  await browser.close()
}
