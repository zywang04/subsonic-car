import { chromium } from '@playwright/test'
import { naturalFocus } from './natural-focus.mjs'
import { pathToFileURL } from 'node:url'

const reasons = new Map([
  ['audio_flac', '请求 MP3，音乐库返回 FLAC。已拦截，请检查 Navidrome 播放器的 MP3 转码与码率。'],
  ['audio_ogg', '请求 MP3，音乐库返回 Ogg。已拦截，请检查 Navidrome 播放器的 MP3 转码与码率。'],
  ['audio_access', '音乐库拒绝音频请求，请检查权限。'],
  ['audio_sample', '曲目或定位已失效，请重新选曲。'],
  ['audio_missing', '未找到音频资源。'],
  ['audio_limited', '音乐库限流，请稍后重试。'],
  ['audio_unavailable', '上游连接失败或超时。'],
  ['audio_stream', '响应格式、范围或大小不符合要求。'],
])

// Production preview never clicks a button, captures the screen or logs page data.
export async function preview(ready, headless = false) {
  let input = ''
  for await (const chunk of process.stdin) input += chunk
  const { origin, pin, code } = JSON.parse(input)
  if (!/^https:\/\/127\.0\.0\.1:\d+$/.test(origin) || !/^[A-Za-z0-9+/]{43}=$/.test(pin) || !/^\d{8}$/.test(code)) {
    throw new Error('Invalid preview session')
  }
  const browser = await chromium.launch({
    headless, channel: process.env.PW_CHANNEL || undefined,
    args: [`--ignore-certificate-errors-spki-list=${pin}`],
    handleSIGINT: false, handleSIGTERM: false,
  })
  let stopping = false
  const stop = () => {
    stopping = true
    void browser.close().catch(() => {})
  }
  process.once('SIGINT', stop)
  process.once('SIGTERM', stop)
  try {
    const page = await browser.newPage({ viewport: null, serviceWorkers: 'block' })
    if (!await naturalFocus(page)) console.log('未能关闭自动化焦点模拟，当前窗口不适合判断后台状态。')
    const closed = new Promise(resolve => {
      page.once('close', resolve)
      browser.once('disconnected', resolve)
    })
    await page.route('**/*', route => {
      if (new URL(route.request().url()).origin !== origin) return route.abort()
      return route.continue()
    })
    page.on('response', response => {
      const url = new URL(response.url())
      if (url.origin !== origin || url.pathname !== '/media/audio') return
      const reason = reasons.get(response.headers()['x-sc-audio-error'])
      const status = response.status()
      const summary = reason ?? (status === 401 ? '设备未授权。' : status === 416 ? '请求的音频范围不可用。'
        : response.ok() ? '网关已接受音频响应，等待浏览器解码。' : '网关未能提供音频。')
      console.log(`[试听] 网关 HTTP ${status}：${summary}`)
    })
    await page.exposeFunction('previewMediaState', state => {
      const label = new Map([[2, '传输中断'], [3, '解码失败'], [4, '音频源不可用'], ['playing', '浏览器开始播放']]).get(state)
      if (label) console.log(`[试听] ${label}`)
    })
    await page.addInitScript(() => {
      for (const event of ['error', 'playing']) {
        document.addEventListener(event, e => {
          if (e.target instanceof HTMLAudioElement) {
            void window.previewMediaState(event === 'playing' ? 'playing' : e.target.error?.code)
          }
        }, true)
      }
    })
    await page.goto(origin)
    await page.getByLabel('一次性配对码').fill(code)
    await page.bringToFront()
    if (!ready) console.log('临时预览已打开。请在 5 分钟内点击「配对」，再点「检查音乐库」。关闭预览标签页或按 Ctrl+C 退出。')
    if (ready) await ready(page)
    await closed
  } catch (error) {
    if (!stopping) throw error
  } finally {
    await browser.close()
    process.off('SIGINT', stop)
    process.off('SIGTERM', stop)
  }
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  preview().catch(() => { process.exitCode = 1 })
}
