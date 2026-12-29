// Invoked only from the isolated HTTPS pairing fixture. Never retain a media URL.
import { expect } from '@playwright/test'
import { naturalFocus } from '../natural-focus.mjs'

function controls(page) {
  const button = name => page.getByRole('button', { name, exact: true })
  const audio = page.locator('audio')
  const position = page.getByTestId('position')
  const playing = letter => expect(page.getByText(`${letter} · 正在播放`, { exact: true })).toBeVisible()
  return { button, audio, position, playing }
}

export async function exercisePlayer(page, show) {
  const { button, audio, position, playing } = controls(page)
  await expect(audio).toHaveCount(1)
  expect(await audio.evaluate(a => a.paused && !a.hasAttribute('src'))).toBe(true)
  const offsets = []
  const responses = []
  function observe(res) {
    const url = new URL(res.url())
    if (url.pathname !== '/media/audio') return
    offsets.push(Number(url.searchParams.get('start')))
    responses.push(res.status())
  }
  page.on('response', observe)
  await expect(button('播放')).toBeInViewport({ ratio: 1 })
  await button('播放').click()
  await playing('A')
  await expect.poll(() => audio.evaluate(a => a.currentTime)).toBeGreaterThan(0.1)
  await button('暂停').click()
  await expect(page.getByText('A · 已暂停')).toBeVisible()
  expect(await audio.evaluate(a => a.paused)).toBe(true)
  await button('继续').click()
  await playing('A')
  for (const seconds of [90, 60, 90]) {
    const time = seconds === 90 ? '1:30' : '1:00'
    await button(time).click()
    await playing('A')
    await expect(page.getByText(`流起点 ${time}`)).toBeVisible()
    await expect.poll(() => audio.evaluate(a => a.currentTime)).toBeGreaterThan(0.05)
    const relative = await audio.evaluate(a => a.currentTime)
    expect(relative).toBeLessThan(5)
    const [m, s] = (await position.innerText()).split(':').map(Number)
    expect(Math.abs(m * 60 + s - seconds - relative)).toBeLessThan(2)
    expect(offsets.at(-1)).toBe(seconds)
    if (seconds === 90 && !responses.includes(206)) await show('07-playing', '静音 MP3 解码与 90 秒定位')
  }
  expect(responses).toContain(200)
  expect(responses).toContain(206)
  const slider = page.getByRole('slider', { name: '播放进度' })
  const count = offsets.length
  await slider.evaluate(el => { el.value = '75'; el.dispatchEvent(new Event('input')) })
  await expect(position).toHaveText('1:15')
  expect(offsets.length).toBe(count)
  await slider.dispatchEvent('pointercancel')
  await expect(position).not.toHaveText('1:15')
  await slider.evaluate(el => { el.value = '70'; el.dispatchEvent(new Event('change')) })
  await playing('A')
  await expect(page.getByText('流起点 1:10')).toBeVisible()
  await button('暂停').click()
  await button('1:00').click()
  await expect(page.getByText('A · 已暂停')).toBeVisible()
  await expect(position).toHaveText('1:00')
  expect(await audio.evaluate(a => a.paused)).toBe(true)
  await button('继续').click()
  await playing('A')
  await expect(page.getByText('流起点 1:00')).toBeVisible()
  await button('下一首').click()
  await playing('B')
  await button('上一首').click()
  await playing('A')
  // Same-task source changes stress stale play() rejections and media events.
  await page.getByRole('list', { name: '测试曲目' }).evaluate(el => {
    const rows = el.querySelectorAll('button')
    for (const i of [1, 0, 2]) rows[i].click()
  })
  await playing('C')
  await button('暂停').click()
  await expect(page.getByText('C · 已暂停')).toBeVisible()
  await expect(audio).toHaveCount(1)
  await show('08-paused', '连续换曲后停在 C，只有一个播放器')
  expect(await audio.evaluate(a => a.paused)).toBe(true)
  page.off('response', observe)
  // Fail a media fetch without breaking the metadata or device session.
  await page.route('**/media/audio?*', route => route.fulfill({ status: 502 }))
  await button('上一首').click()
  await expect(page.getByRole('alert')).toContainText('转码失败')
  await page.unroute('**/media/audio?*')
  await button('重试').click()
  await playing('B')
}

export async function exerciseEndings(page, show) {
  const { audio, button, playing } = controls(page)
  await audio.evaluate(a => {
    window.endedCount = 0
    a.addEventListener('ended', () => window.endedCount++)
  })
  await button('播放').click()
  for (const letter of ['A', 'B', 'C']) {
    await playing(letter)
    if (letter === 'B') await show('09-natural', '第一首自然结束，无需手动点击进入 B')
  }
  await expect(page.getByText('C · 已播完')).toBeVisible({ timeout: 6000 })
  expect(await page.evaluate(() => window.endedCount)).toBe(3)
  expect(await audio.evaluate(a => a.ended && a.paused)).toBe(true)
  if (process.env.SC_DEMO === '1') {
    expect(await naturalFocus(page), 'Check Playwright focus emulation compatibility').toBe(true)
    // A real foreground tab, not a visibility override. Record media events
    // in the player tab and only inspect them once playback has advanced.
    await audio.evaluate(a => {
      window.hiddenEvents = []
      for (const name of ['ended', 'playing']) {
        a.addEventListener(name, () => {
          if (document.visibilityState === 'hidden') window.hiddenEvents.push(name)
        })
      }
    })
    await button('重播').click()
    await playing('A')
    const other = await page.context().newPage()
    try {
      await other.setContent('<main style="font:24px system-ui;padding:10%">播放页已切到后台。正在等待三首静音样本自然结束，请勿切换标签页。</main>')
      await other.bringToFront()
      await expect.poll(() => page.evaluate(() => document.visibilityState)).toBe('hidden')
      await expect.poll(() => page.evaluate(() => window.endedCount), { timeout: 16000 }).toBe(6)
      expect(await page.evaluate(() => window.hiddenEvents)).toEqual(['ended', 'playing', 'ended', 'playing', 'ended'])
    } finally { await other.close() }
    await page.bringToFront()
    await page.getByText('播放事件与系统控制').click()
    const events = page.getByRole('list', { name: '播放事件' })
    await expect(events).toContainText('后台 · C · 开始播放')
    await events.scrollIntoViewIfNeeded()
    await show('12-background', '桌面 Chrome 隐藏标签页自然跨曲两次')
    await page.getByText('播放事件与系统控制').click()
  }
  await button('播完停止').click()
  await page.getByRole('button', { name: /短样本三/ }).click()
  await playing('C')
  await playing('A')
  await button('暂停').click()
  await button('重新选曲').click()
  await expect(page.getByRole('button', { name: /可定位样本/ })).toBeVisible()
  expect(await audio.evaluate(a => a.paused && !a.hasAttribute('src'))).toBe(true)
  // No stream yet: a non-transcoded source cannot seek. Don't fake progress.
  await button('1:00').click()
  await expect(page.getByRole('alert')).toContainText('无法定位')
  await button('从头播放').click()
  await playing('A')
  await expect.poll(() => audio.evaluate(a => a.seekable.length && a.seekable.end(0))).toBeGreaterThan(60)
  await button('1:00').click()
  await expect.poll(() => audio.evaluate(a => a.currentTime)).toBeGreaterThanOrEqual(60)
  await expect(page.getByText('流起点 0:00')).toBeVisible()
  await button('暂停').click()
}
