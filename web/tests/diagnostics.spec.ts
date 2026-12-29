import { expect, test } from '@playwright/test'

test('视口随窗口更新，车机和窄窗口均无横向溢出', async ({ page }) => {
  await page.goto('/')
  for (const [width, height] of [[1280, 720], [1152, 648], [960, 540], [360, 640]]) {
    await page.setViewportSize({ width, height })
    await expect(page.getByTestId('viewport')).toHaveText(`${width} × ${height}`)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width)
  }
})

test('隐藏后返回保留计数，不把重复事件记为多次隐藏', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByText('可见 · 隐藏过 0 次')).toBeVisible()
  // 模拟 DOM 事件，仅验证页面状态同步，不代表实际车机行为。
  await page.evaluate(() => {
    for (const value of ['hidden', 'hidden', 'visible']) {
      Object.defineProperty(document, 'visibilityState', { configurable: true, value })
      document.dispatchEvent(new Event('visibilitychange'))
    }
  })
  await expect(page.getByText('可见 · 隐藏过 1 次')).toBeVisible()
})

test('缺少 VisualViewport 和媒体控制时降级展示', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(window, 'visualViewport', { value: null })
    Reflect.deleteProperty(Navigator.prototype, 'mediaSession')
  })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: /窗口估算/ })).toBeVisible()
  await expect(page.getByText('未检测到', { exact: true })).toBeVisible()
  await expect(page.getByText('不可用', { exact: true })).toBeVisible()
})
