import { expect } from '@playwright/test'

// A fresh tab on the same authorized origin: verify reopening without autoplay.
// Inject system callbacks here only; actual Tesla hardware delivery is manual.
export async function exerciseObservations(original, show) {
  const page = await original.context().newPage()
  try {
    await page.addInitScript(() => {
      const handlers = {}
      window.system = { handlers }
      Object.defineProperty(navigator, 'mediaSession', { value: {
        setActionHandler(name, fn) {
          if (name === 'seekforward') throw new Error('unsupported')
          handlers[name] = fn
        },
        setPositionState(info) { window.system.position = info?.position },
      } })
      Object.defineProperty(navigator, 'clipboard', { value: {
        async writeText(text) { window.reportText = text },
      } })
    })
    await page.goto(original.url())
    const audio = page.locator('audio')
    const action = (name, details = {}) => page.evaluate(([name, details]) => window.system.handlers[name](details), [name, details])
    const state = text => expect(page.getByText(text, { exact: true })).toBeVisible()
    await state('B · 上次播放')
    expect(await audio.evaluate(a => a.paused && !a.src)).toBe(true)
    await page.getByRole('button', { name: '继续', exact: true }).click()
    await state('B · 正在播放')
    await action('pause')
    await state('B · 已暂停')
    await action('play')
    await state('B · 正在播放')
    await action('previoustrack')
    await state('A · 正在播放')
    await action('seekto', { seekTime: 90 })
    await state('A · 正在播放')
    await expect.poll(() => page.evaluate(() => window.system.position)).toBeGreaterThanOrEqual(90)
    await action('seekbackward', { seekOffset: 30 })
    await state('A · 正在播放')
    await expect.poll(() => page.evaluate(() => window.system.position)).toBeLessThan(65)
    await action('nexttrack')
    await state('B · 正在播放')
    await page.evaluate(() => {
      Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(await audio.evaluate(a => !a.paused)).toBe(true)
    // Lose a pause event while hidden. Foreground reconciliation must not resume.
    await audio.evaluate(a => {
      a.addEventListener('pause', e => e.stopImmediatePropagation(), { capture: true, once: true })
      a.pause()
    })
    await page.evaluate(() => {
      delete document.visibilityState
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await state('B · 已暂停')
    await page.getByText('播放事件与系统控制').click()
    const list = page.getByRole('list', { name: '播放事件' })
    await expect(list).toContainText('校准播放状态')
    await expect(list).toContainText('浏览器拒播')
    await expect(list).toContainText('页面隐藏')
    await expect(list).toContainText('系统定位')
    await expect(page.locator('.timeline p').first()).not.toContainText('快进')
    await page.getByRole('button', { name: '复制脱敏报告' }).click()
    expect(await page.evaluate(() => {
      const report = window.reportText
      return report.includes('收到动作：播放、暂停') && !/https?:|\/media|marker|设备 ID|合成样本|LongSynthetic|[0-9a-f]{16}/i.test(report)
    })).toBe(true)
    await list.scrollIntoViewIfNeeded()
    await show('11-timeline', '系统动作模拟、前后台状态校准和脱敏时间线', page)
    await page.getByRole('button', { name: '重置队列' }).click()
    expect(await page.evaluate(() => Object.values(window.system.handlers).every(v => v === null))).toBe(true)
  } finally { await page.close() }
}

export async function exerciseStorageFallback(original) {
  const page = await original.context().newPage()
  try {
    await page.addInitScript(() => {
      Object.defineProperty(window, 'indexedDB', { get() { throw new DOMException('blocked', 'SecurityError') } })
      Object.defineProperty(navigator, 'mediaSession', { value: undefined })
    })
    await page.goto(original.url())
    await expect(page.getByText(/本机存储不可用/)).toBeVisible()
    await page.getByRole('button', { name: '检查音乐库' }).click()
    await page.getByRole('button', { name: '播放', exact: true }).click()
    await expect(page.getByText('A · 正在播放')).toBeVisible()
    await page.getByText('播放事件与系统控制').click()
    await expect(page.getByText(/Media Session 不可用/)).toBeVisible()
    await page.reload()
    await expect(page.getByRole('button', { name: '检查音乐库' })).toBeEnabled()
    await expect(page.getByRole('list', { name: '测试曲目' })).toHaveCount(0)
  } finally { await page.close() }
}
