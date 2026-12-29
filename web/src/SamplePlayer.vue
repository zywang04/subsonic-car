<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { clock, usePlayer, type Report } from './player'

import type { Cursor } from './snapshot'
const props = defineProps<{ audio: HTMLAudioElement; report: Report; restored?: Cursor }>()
const emit = defineEmits<{ expired: []; save: [cursor: Cursor, report?: Report] }>()
const { index, song, state, action, loop, start, position, preview, warning, open, toggle, seek, lines, mediaSummary } =
  usePlayer(props.audio, props.report, () => emit('expired'), props.restored,
    (cursor, report) => emit('save', cursor, report))
const songs = props.report.songs
const letters = ['A', 'B', 'C']

const deck = ref<HTMLElement>()
onMounted(() => deck.value?.scrollIntoView({ block: 'nearest' }))

const copied = ref('')
const fallback = ref('')
async function copyReport() {
  const caps = props.report.capabilities
  const text = [
    'Subsonic Car · M0 本机播放记录',
    `窗口 ${window.innerWidth} × ${window.innerHeight} · 目标 MP3 128 kbps`,
    `上次声明：转码偏移 ${!!caps.transcodeOffset} · 转码决策 ${!!caps.transcoding}`,
    mediaSummary.value, ...lines.value,
  ].join('\n')
  try {
    await navigator.clipboard.writeText(text)
    copied.value = '已复制脱敏报告。'
    fallback.value = ''
  } catch {
    copied.value = '浏览器未允许复制，请手动复制下方文字。'
    fallback.value = text
  }
}

function cancelPreview(e: Event) {
  preview.value = undefined
  const slider = e.target as HTMLInputElement
  slider.value = String(Math.floor(position.value))
}
</script>

<template>
  <div ref="deck" class="deck">
    <div class="transport">
      <div class="indicator"><b>{{ letters[index] }} · {{ state }}</b><span>目标 MP3 · 128 kbps</span></div>
      <h3 :title="song.title">{{ song.title }}</h3>
      <input type="range" aria-label="播放进度" min="0" :max="song.duration - 1" step="1"
        :value="Math.floor(preview ?? position)" :aria-valuetext="clock(preview ?? position)"
        @input="preview = ($event.target as HTMLInputElement).valueAsNumber"
        @change="seek(($event.target as HTMLInputElement).valueAsNumber)"
        @pointercancel="cancelPreview" @keydown.esc="cancelPreview" />
      <div class="time">
        <span data-testid="position">{{ clock(preview ?? position) }}</span>
        <span>{{ preview != null ? '定位预览' : state === '上次播放' ? '已保存位置' : `流起点 ${clock(start)}` }}</span>
        <span>{{ clock(song.duration) }}</span>
      </div>
      <div class="controls">
        <button aria-label="上一首" :disabled="index === 0" @click="open(index - 1)">
          <svg viewBox="0 0 24 24"><path d="M4 4h3v16H4zM20 4v16L8 12z" /></svg>
        </button>
        <button class="primary" :aria-label="action" @click="toggle">
          <svg v-if="action === '暂停'" viewBox="0 0 24 24"><path d="M5 4h5v16H5zm9 0h5v16h-5z" /></svg>
          <svg v-else-if="action === '播放'" viewBox="0 0 24 24"><path d="M6 3v18l15-9z" /></svg>
          <template v-else>{{ action }}</template>
        </button>
        <button aria-label="下一首" :disabled="index + 1 === songs.length" @click="open(index + 1)">
          <svg viewBox="0 0 24 24"><path d="M17 4h3v16h-3zM4 4v16l12-8z" /></svg>
        </button>
      </div>
      <div class="options">
        <button v-for="sec in [60, 90]" :key="sec" :disabled="song.duration <= sec" @click="seek(sec)">{{ clock(sec) }}</button>
        <button :aria-pressed="loop" @click="loop = !loop">{{ loop ? '列表循环' : '播完停止' }}</button>
      </div>
      <div v-if="warning" role="alert">{{ warning }} <button @click="open(index)">从头播放</button></div>
    </div>
    <ol aria-label="测试曲目">
      <li v-for="(item, i) in songs" :key="item.id">
        <button class="track" :aria-current="i === index ? 'true' : undefined" @click="open(i)">
          <b>{{ letters[i] }}</b>
          <span>{{ item.title }}<small v-if="item.artist">{{ item.artist }}</small></span>
          <span class="format">{{ item.suffix.toUpperCase() || '未知' }} · {{ clock(item.duration) }}</span>
        </button>
      </li>
    </ol>
  </div>
  <details class="timeline">
    <summary>播放事件与系统控制</summary>
    <p>{{ mediaSummary }}</p>
    <p>仅显示最近 60 条事件。后台指页面隐藏，不代表实际出声。报告不含曲名、设备 ID 或链接。</p>
    <button @click="copyReport">复制脱敏报告</button>
    <span aria-live="polite">{{ copied }}</span>
    <textarea v-if="fallback" readonly aria-label="脱敏报告" :value="fallback" @focus="($event.target as HTMLTextAreaElement).select()" />
    <ol aria-label="播放事件" class="events">
      <li v-for="(line, i) in [...lines].reverse()" :key="i">{{ line }}</li>
    </ol>
  </details>
</template>

<style scoped>
.deck { margin-top: 16px; scroll-margin: 12px; display: grid; grid-template-columns: minmax(306px, 38%) minmax(0, 1fr); gap: 24px; }
.transport { min-width: 0; }
.timeline { margin-top: 16px; border-top: 1px solid var(--line); }
summary { cursor: pointer; line-height: 56px; font-weight: 600; color: var(--accent); }
.timeline p { margin-top: 4px; }
.timeline button { margin: 12px 12px 12px 0; padding: 0 16px; }
.timeline textarea { box-sizing: border-box; width: 100%; height: 180px; font: inherit; }
.events { max-height: 280px; overflow-y: auto; font-size: 16px; font-variant-numeric: tabular-nums; }
.indicator, .time, .controls, .options { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.indicator, .time, small, .format { color: var(--muted); font-size: 16px; font-variant-numeric: tabular-nums; }
.indicator { flex-wrap: wrap; }
b { color: var(--accent); }
h3 { margin: 6px 0 0; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; font-size: 24px; }
input { width: 100%; height: 56px; margin: 0; display: block; accent-color: var(--accent); cursor: pointer; touch-action: pan-y; }
.controls { justify-content: space-evenly; margin: 12px 0; }
button { font: inherit; font-weight: 600; min-height: 56px; min-width: 56px; color: inherit; background: var(--line); border: 0; border-radius: 12px; cursor: pointer; }
button:focus-visible, input:focus-visible { outline: 3px solid var(--accent); outline-offset: 2px; }
button:disabled { opacity: .4; cursor: default; }
svg { display: block; margin: auto; stroke: none; fill: currentColor; width: 28px; height: 28px; }
.primary { width: 80px; height: 80px; border-radius: 50%; background: var(--accent); color: var(--panel); }
.primary svg { width: 36px; height: 36px; }
.options button { flex: 1; font-size: 16px; }
.options button:last-child { flex: 1.5; }
[aria-pressed=true] { color: var(--accent); }
[role=alert] { margin-top: 12px; font-size: 16px; }
ol { list-style: none; margin: 0; padding: 0; }
li + li { margin-top: 8px; }
.track { display: grid; align-items: center; grid-template-columns: 24px 1fr auto; gap: 12px; width: 100%; min-height: 80px; padding: 12px; text-align: left; overflow-wrap: anywhere; background: transparent; }
.track[aria-current] { background: var(--line); box-shadow: inset 4px 0 var(--accent); }
small, .format { display: block; font-weight: 400; }
.format { max-width: 150px; }
@media (max-width: 760px) {
  .deck { grid-template-columns: minmax(0, 1fr); gap: 16px; }
  .track { grid-template-columns: 20px 1fr; gap: 4px 8px; }
  .format { grid-column: 2; }
}
</style>
