<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import DevicePairing from './DevicePairing.vue'
import LibraryCheck from './LibraryCheck.vue'

const viewport = window.visualViewport
function readScreen() {
  return {
    width: Math.round(viewport?.width ?? window.innerWidth),
    height: Math.round(viewport?.height ?? window.innerHeight),
    ratio: window.devicePixelRatio,
    scale: viewport?.scale,
    visible: document.visibilityState === 'visible',
  }
}

const screen = ref(readScreen())
const hiddenCount = ref(0)
function updateScreen() {
  const next = readScreen()
  if (screen.value.visible && !next.visible) hiddenCount.value++
  screen.value = next
}

const events = new AbortController()
const options = { signal: events.signal }
window.addEventListener('resize', updateScreen, options)
window.addEventListener('pageshow', updateScreen, options)
viewport?.addEventListener('resize', updateScreen, options)
document.addEventListener('visibilitychange', updateScreen, options)
onUnmounted(() => events.abort())

const hasMediaSession = 'mediaSession' in navigator
const hasIndexedDB = 'indexedDB' in window
const audio = ref<HTMLAudioElement>()
const formats = ref<{ label: string; hint: string }[]>([])
onMounted(() => {
  formats.value = [
    ['MP3', 'audio/mpeg'],
    ['Ogg / Opus', 'audio/ogg; codecs="opus"'],
    ['FLAC', 'audio/flac'],
  ].map(([label, mime]) => ({ label, hint: audio.value!.canPlayType(mime) }))
})
</script>

<template>
  <main>
    <header>
      <div class="brand">
        <svg viewBox="0 0 32 32" width="32" height="32" aria-hidden="true">
          <path d="M3 14v4m6-10v16m7-21v26m7-19v12m6-8v4" />
        </svg>
        Subsonic Car
      </div>
      <span>M0 · 本机检测</span>
    </header>
    <audio ref="audio" preload="none" />
    <DevicePairing v-slot="{ expire, scope }">
      <LibraryCheck v-if="audio" :key="scope" :scope="scope" :audio="audio" @expired="expire" />
    </DevicePairing>
    <h1>车机环境检测</h1>
    <div class="panels">
      <section>
        <h2>{{ viewport ? '可视窗口' : '窗口估算' }} · CSS 像素</h2>
        <strong data-testid="viewport">{{ screen.width }} × {{ screen.height }}</strong>
        <dl>
          <div><dt>像素比</dt><dd>{{ screen.ratio }}</dd></div>
          <div><dt>视口缩放</dt><dd>{{ screen.scale == null ? '不可用' : `${Math.round(screen.scale * 100)}%` }}</dd></div>
          <div><dt>页面状态</dt><dd>{{ screen.visible ? '可见' : '已隐藏' }} · 隐藏过 {{ hiddenCount }} 次</dd></div>
        </dl>
      </section>
      <section>
        <h2>浏览器能力</h2>
        <dl>
          <div><dt>Media Session</dt><dd>{{ hasMediaSession ? '检测到接口' : '未检测到' }}</dd></div>
          <div><dt>IndexedDB</dt><dd>{{ hasIndexedDB ? '检测到接口' : '未检测到' }}</dd></div>
          <div v-for="format in formats" :key="format.label">
            <dt>{{ format.label }}</dt>
            <dd>{{ format.hint === 'probably' ? '很可能支持' : format.hint === 'maybe' ? '可能支持' : '未声明支持' }}</dd>
          </div>
        </dl>
      </section>
    </div>
    <p>停车后收起浏览器再打开，查看隐藏次数。这里只检测浏览器接口，不能证明后台播放可用。</p>
  </main>
</template>

<style>
:root {
  font: 18px/1.45 system-ui, sans-serif;
  color: #17202a;
  background: #f1f3f6;
  --panel: #fff;
  --muted: #536171;
  --accent: #185dc4;
  --line: #e3e7ed;
}
@media (prefers-color-scheme: dark) {
  :root {
    color: #f2f4f7;
    background: #101317;
    --panel: #1d2229;
    --muted: #b0bbc8;
    --accent: #89b9ff;
    --line: #303740;
  }
}
body, dl, dd { margin: 0; }
main { max-width: 1100px; margin: auto; padding: clamp(16px, 3vw, 40px); }
header, .brand, dl div { display: flex; align-items: center; gap: 12px; }
header, dl div { justify-content: space-between; flex-wrap: wrap; }
.brand { font-size: 21px; font-weight: 650; }
svg { stroke: var(--accent); stroke-width: 3; stroke-linecap: round; }
h1 { margin: 24px 0 16px; font-size: 30px; }
h2, header span, dt, p { color: var(--muted); }
h2 { font-size: 18px; margin: 0 0 10px; }
.panels { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); gap: 16px; }
section { padding: 20px 24px; background: var(--panel); border-radius: 12px; }
strong { display: block; font-size: clamp(30px, 5vw, 56px); color: var(--accent); margin-bottom: 12px; }
strong, dd { font-variant-numeric: tabular-nums; }
dl div { padding: 9px 0; }
dl div + div { border-top: 1px solid var(--line); }
p { margin: 16px 0 0; font-size: 16px; }
</style>
