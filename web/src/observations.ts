import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import type { Song } from './player'

const labels = {
  selected: '队列就绪', restored: '恢复快照', load: '切换音频源', request: '请求播放', playing: '开始播放',
  waiting: '正在缓冲', paused: '暂停', ended: '自然结束', complete: '队列结束', next: '自动换曲',
  seek: '定位请求', seeked: '原生定位完成', unavailable: '无法定位', rejected: '浏览器拒播',
  error: '播放失败', hidden: '页面隐藏', visible: '页面可见', leave: '离开页面', reconcile: '校准播放状态',
  play: '系统播放', pause: '系统暂停', previoustrack: '系统上一首', nexttrack: '系统下一首',
  seekto: '系统定位', seekforward: '系统快进', seekbackward: '系统快退',
} as const

type Kind = keyof typeof labels
export type Entry = { kind: Kind; at: number; index: number; position: number; start: number; hidden: boolean }
const limit = 60

// Never interpolate stored strings, metadata, URLs, browser errors or device IDs.
function safe(row: Entry) {
  return row && typeof row.kind === 'string' && Object.hasOwn(labels, row.kind) &&
    [row.at, row.index, row.position, row.start].every(n => Number.isSafeInteger(n) && n >= 0) &&
    row.index < 3 && typeof row.hidden === 'boolean'
}

export function useObservations(index: Ref<number>, position: Ref<number>, start: Ref<number>, saved?: Entry[]) {
  const entries = ref<Entry[]>(Array.isArray(saved) ? saved.slice(-limit).filter(safe) : [])
  function record(kind: Kind) {
    entries.value.push({ kind, at: Date.now(), index: index.value, position: Math.floor(position.value),
      start: start.value, hidden: document.visibilityState === 'hidden' })
    if (entries.value.length > limit) entries.value.shift()
  }
  const lines = computed(() => entries.value.map(row => {
    const seconds = Math.max(0, row.at - entries.value[0].at) / 1000
    return `+${seconds.toFixed(1)}s · ${row.hidden ? '后台' : '前台'} · ${'ABC'[row.index]} · ${labels[row.kind]} · ${row.position}s / 起点 ${row.start}s`
  }))
  return { entries, record, lines }
}

type Commands = {
  play: () => void; pause: () => void; nexttrack: () => void; previoustrack: () => void
  seekto: (seconds: number) => void
}

export function useMediaSession(song: Ref<Song>, position: Ref<number>, state: Ref<string>,
  commands: Commands, record: (kind: Kind) => void) {
  const session = navigator.mediaSession
  const registered: MediaSessionAction[] = []
  const received = ref<MediaSessionAction[]>([])
  const controls = ['play', 'pause', 'previoustrack', 'nexttrack', 'seekto', 'seekbackward', 'seekforward'] as const
  if (session) {
    for (const action of controls) {
      try {
        session.setActionHandler(action, details => {
          if (!received.value.includes(action)) received.value.push(action)
          record(action)
          if (action === 'seekto') {
            if (typeof details.seekTime === 'number' && Number.isFinite(details.seekTime)) commands.seekto(details.seekTime)
          } else if (action === 'seekforward' || action === 'seekbackward') {
            const delta = details.seekOffset ?? 10
            if (Number.isFinite(delta)) commands.seekto(position.value + (action === 'seekforward' ? delta : -delta))
          } else commands[action]()
        })
        registered.push(action)
      } catch { /* Some engines implement only a subset of actions. */ }
    }
    let published: Song | undefined
    let lastSecond = -1
    watch([song, state, position], ([track, phase, seconds]) => {
      // A restored queue must not claim the system player until playback begins.
      if (!published && phase !== '正在播放') return
      if (published !== track) {
        published = track
        lastSecond = -1
        try { session.metadata = new MediaMetadata({ title: track.title, artist: track.artist }) } catch { /* optional */ }
      }
      try { session.playbackState = phase === '正在播放' ? 'playing' : 'paused' } catch { /* optional */ }
      if (lastSecond === Math.floor(seconds) || !Number.isFinite(seconds) || track.duration <= 0) return
      lastSecond = Math.floor(seconds)
      try {
        session.setPositionState?.({ duration: track.duration, playbackRate: 1, position: Math.min(track.duration, Math.max(0, seconds)) })
      } catch { /* optional */ }
    })
    onBeforeUnmount(() => {
      for (const action of registered) {
        try { session.setActionHandler(action, null) } catch { /* optional */ }
      }
      if (!published) return
      try { session.metadata = null } catch { /* optional */ }
      try { session.playbackState = 'none' } catch { /* optional */ }
      try { session.setPositionState?.() } catch { /* optional */ }
    })
  }
  return computed(() => !session ? 'Media Session 不可用，仍可使用页面控制' :
    `已注册：${controls.filter(a => registered.includes(a)).map(a => labels[a].slice(2)).join('、') || '无'}；收到动作：${controls.filter(a => received.value.includes(a)).map(a => labels[a].slice(2)).join('、') || '暂无'}`)
}
