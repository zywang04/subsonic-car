import { expect } from '@playwright/test'

// Reload can abort pending writes. A separate connection sees committed state only.
function snapshot(page, count = false) {
  return page.evaluate(count => new Promise((resolve, reject) => {
    const open = indexedDB.open('subsonic-car-m0')
    open.onerror = () => reject(open.error)
    open.onsuccess = () => {
      const db = open.result
      try {
        const store = db.transaction('samples').objectStore('samples')
        const read = count ? store.count() : store.get('progress')
        read.onerror = () => reject(read.error)
        read.onsuccess = () => resolve(read.result)
      } finally { db.close() }
    }
  }), count)
}

export async function expectEmptySnapshot(page) {
  await expect.poll(() => snapshot(page, true)).toBe(0)
}

export async function exerciseResume(page, show) {
  const button = name => page.getByRole('button', { name, exact: true })
  const audio = page.locator('audio')
  const position = page.getByTestId('position')
  const playing = page.getByText('B · 正在播放', { exact: true })
  await button('1:00').click()
  await expect(playing).toBeVisible()
  await button('暂停').click()
  await button('播完停止').click()
  await expect(button('列表循环')).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => snapshot(page)).toMatchObject({ index: 1, loop: true })
  const saved = await position.innerText()
  let requests = 0
  function observe(request) {
    if (['/media/audio', '/api/library/check'].includes(new URL(request.url()).pathname)) requests++
  }
  page.on('request', observe)
  await page.reload()
  await expect(page.getByText('B · 上次播放')).toBeVisible()
  await expect(position).toHaveText(saved)
  await expect(button('列表循环')).toBeVisible()
  await expect(button('继续')).toBeInViewport({ ratio: 1 })
  await show('10-restored', '刷新保留 B 与绝对秒数，不自动播放')
  expect(await audio.evaluate(a => a.paused && !a.hasAttribute('src'))).toBe(true)
  expect(requests).toBe(0)
  page.off('request', observe)
  await button('继续').click()
  await expect(playing).toBeVisible()
  await expect.poll(() => audio.evaluate(a => a.currentTime)).toBeGreaterThan(0)
  const [m,s] = saved.split(':').map(Number)
  const [rm,rs] = (await position.innerText()).split(':').map(Number)
  expect(Math.abs(60 * (rm-m) + rs-s)).toBeLessThanOrEqual(2)
  await button('暂停').click()
  await page.reload()
  await expect(button('继续')).toBeVisible()
  await audio.evaluate(a => {
    a.play = () => {
      delete a.play
      return Promise.reject(new DOMException('blocked', 'NotAllowedError'))
    }
  })
  await button('继续').click()
  await expect(page.getByText('B · 点按继续')).toBeVisible()
  await button('继续').click()
  await expect(playing).toBeVisible()
  await button('暂停').click()
}

export async function exerciseNativeResume(page) {
  const audio = page.locator('audio')
  await expect.poll(async () => (await snapshot(page))?.position).toBeGreaterThanOrEqual(60)
  await page.reload()
  await expect(page.getByText('A · 上次播放')).toBeVisible()
  await page.getByRole('button', { name: '继续', exact: true }).click()
  await expect.poll(() => audio.evaluate(a => !a.paused && !a.muted && a.currentTime >= 60)).toBe(true)
  await page.getByRole('button', { name: '重置队列' }).click()
  await expect(page.getByRole('list', { name: '测试曲目' })).toHaveCount(0)
  await expectEmptySnapshot(page)
  await page.reload()
  await expect(page.getByRole('button', { name: '检查音乐库' })).toBeEnabled()
  await expect(page.getByRole('list', { name: '测试曲目' })).toHaveCount(0)
}
