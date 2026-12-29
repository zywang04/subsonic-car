<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import SamplePlayer from './SamplePlayer.vue'
import type { Report } from './player'

import { useSnapshot, type Cursor } from './snapshot'

const props = defineProps<{ audio: HTMLAudioElement; scope: string }>()
const { read, write, notice } = useSnapshot(props.scope)
const restored = ref<Cursor>()
const restoring = ref(true)
onMounted(async () => {
  const saved = await read()
  if (saved) {
    restored.value = saved.cursor
    report.value = saved.report
  }
  restoring.value = false
})

function reset() {
  write()
  restored.value = undefined
  report.value = undefined
  message.value = ''
}
const emit = defineEmits<{ expired: [] }>()
const report = ref<Report>()
const loading = ref(false)
const message = ref('')
let pending: AbortController | undefined

async function inspect() {
  if (loading.value) return
  loading.value = true
  reset()
  pending = new AbortController()
  const timeout = window.setTimeout(() => pending?.abort(), 15000)
  try {
    const response = await fetch('/api/library/check', {
      cache: 'no-store', redirect: 'error', signal: pending.signal,
    })
    if (response.status === 401) {
      emit('expired')
      return
    }
    const data = await response.json()
    if (!response.ok) {
      if (!data.requestId || !data.code?.startsWith('library_')) throw new Error()
      message.value = data.message
      return
    }
    if (!data.capabilities || !Array.isArray(data.songs)) throw new Error()
    report.value = data
  } catch {
    message.value = '无法完成音乐库检查，请检查连接后重试。'
  } finally {
    clearTimeout(timeout)
    loading.value = false
  }
}

onUnmounted(() => pending?.abort())
</script>

<template>
  <section aria-labelledby="library-title" :aria-busy="loading">
    <div class="heading">
      <div>
        <h2 id="library-title">音乐库检查</h2>
        <p>停车后点选曲目播放，不提交收听统计。重新选曲会停止播放。</p>
      </div>
      <button v-if="report?.songs.length" type="button" class="secondary" @click="reset">重置队列</button>
      <button type="button" :disabled="loading || restoring" @click="inspect">
        {{ loading ? '检查中…' : report ? '重新选曲' : '检查音乐库' }}
      </button>
    </div>
    <p v-if="notice">{{ notice }}</p>
    <p v-if="message" role="status">{{ message }}</p>
    <template v-if="report">
      <p role="status">{{ restored ? '本机记录 · 上次检查' : 'API Key 验证通过' }} · 转码偏移：{{ report.capabilities.transcodeOffset ? '已声明' : '未声明' }} · 转码决策：{{ report.capabilities.transcoding ? '已声明' : '未声明' }}</p>
      <SamplePlayer v-if="report.songs.length" :audio="audio" :report="report" :restored="restored" @save="write" @expired="emit('expired')" />
      <p v-if="!report.songs.length">本批未找到可用曲目，请检查曲库内容或访问权限。</p>
      <p v-else-if="report.songs.length < 3">本批不足三首，可重新选曲。</p>
    </template>
  </section>
</template>

<style scoped>
section { margin-top: 16px; }
.heading { display: flex; gap: 12px; justify-content: space-between; align-items: center; flex-wrap: wrap; }
h2 { margin: 0; color: inherit; font-size: 22px; }
.heading p { margin-top: 4px; }
button {
  font: inherit; font-weight: 600; min-height: 56px; padding: 0 20px; cursor: pointer;
  border: 0; border-radius: 10px; background: var(--accent); color: var(--panel);
}
button.secondary { color: var(--accent); background: var(--line); margin-left: auto; }
button:focus-visible { outline: 3px solid var(--accent); outline-offset: 3px; }
button:disabled { opacity: .65; cursor: wait; }
</style>
