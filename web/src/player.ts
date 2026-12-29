import { computed, onBeforeUnmount, ref, toRaw, watch } from 'vue'
import { useMediaSession, useObservations } from './observations'
import type { Cursor } from './snapshot'

export type Song = { id: string; marker?: string; title: string; artist: string; duration: number; suffix: string }
export type Report = {
  capabilities: { transcodeOffset: boolean; transcoding: boolean }
  songs: Song[]
}

export function clock(seconds: number) {
  const whole = Math.floor(seconds)
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`
}

type State = '上次播放' | '待播放' | '正在加载' | '正在播放' | '正在缓冲' | '已暂停' | '点按继续' | '播放失败' | '已播完'

// The element belongs to App. A sample queue owns only its listeners and source.
export function usePlayer(audio: HTMLAudioElement, report: Report, expired: () => void,
  restored: Cursor | undefined, save: (cursor: Cursor, queue?: Report) => void) {
  const songs = report.songs
  const index = ref(restored?.index ?? 0)
  const song = computed(() => songs[index.value])
  const state = ref<State>(restored?.finished ? '已播完' : restored ? '上次播放' : '待播放')
  const loop = ref(restored?.loop ?? false)
  const start = ref(0)
  const position = ref(restored?.position ?? 0)
  const preview = ref<number>()
  const warning = ref('')
  const active = computed(() => ['正在播放', '正在加载', '正在缓冲'].includes(state.value))
  const offset = computed(() => report.capabilities.transcodeOffset && ['flac', 'ogg', 'oga'].includes(song.value.suffix))
  const action = computed(() => {
    if (active.value) return '暂停'
    if (state.value === '播放失败') return '重试'
    if (state.value === '已播完') return '重播'
    return state.value === '待播放' ? '播放' : '继续'
  })
  let generation = 0
  let attempt = 0
  let listeners = new AbortController()
  let consumed = false
  let lastSave = 0
  let nativeTarget: number | undefined
  const lifetime = new AbortController()
  const { entries, record, lines } = useObservations(index, position, start, restored?.events)
  record(restored ? 'restored' : 'selected')
  function checkpoint(queue?: Report) {
    lastSave = performance.now()
    save({ index: index.value, position: position.value, loop: loop.value, finished: state.value === '已播完',
      events: toRaw(entries.value).map(row => ({ ...toRaw(row) })) }, queue)
  }
  watch(loop, () => checkpoint(), { flush: 'sync' })
  if (!restored) checkpoint(report)
  function sampleTime() {
    if (nativeTarget === undefined && audio.hasAttribute('src') && audio.currentSrc === audio.src &&
        !audio.error && audio.readyState >= 1 && Number.isFinite(audio.currentTime)) {
      position.value = Math.min(song.value.duration, start.value + audio.currentTime)
    }
  }
  function flush() { sampleTime(); checkpoint() }
  function reconcile() {
    if (!audio.hasAttribute('src') || audio.error || audio.ended || consumed) return
    if (audio.paused && active.value) {
      state.value = '已暂停'
      record('reconcile')
    } else if (!audio.paused && !active.value && audio.readyState >= 3 && nativeTarget === undefined) {
      state.value = '正在播放'
      record('reconcile')
    }
  }
  window.addEventListener('pagehide', () => { record('leave'); flush() }, { signal: lifetime.signal })
  window.addEventListener('pageshow', reconcile, { signal: lifetime.signal })
  document.addEventListener('visibilitychange', () => {
    const visible = document.visibilityState === 'visible'
    record(visible ? 'visible' : 'hidden')
    if (visible) reconcile()
    flush()
  }, { signal: lifetime.signal })

  function clear() {
    ++generation
    ++attempt
    listeners.abort()
    nativeTarget = undefined
    audio.pause()
    audio.muted = false
    audio.removeAttribute('src')
    audio.load() // Cancel the old network request, even while it is buffering.
    preview.value = undefined
    warning.value = ''
  }
  onBeforeUnmount(() => { lifetime.abort(); clear() })

  function fail() {
    if (state.value === '播放失败') return
    ++attempt
    audio.pause()
    state.value = '播放失败'
    record('error')
    checkpoint()
    warning.value = start.value || nativeTarget !== undefined ? '定位失败，请重试或从头播放。' : '音频中断或转码失败，请检查连接和转码设置。'
    const current = generation
    void fetch('/api/session', { cache: 'no-store', redirect: 'error', signal: listeners.signal })
      .then(r => { if (current === generation && r.status === 401) expired() })
      .catch(() => {})
  }

  function play() {
    const id = ++attempt
    state.value = '正在加载'
    record('request')
    void audio.play().catch(error => {
      if (attempt !== id) return
      if (error.name === 'NotAllowedError') {
        state.value = '点按继续'
        record('rejected')
        checkpoint()
      }
      else if (error.name === 'AbortError' && audio.paused && !audio.error) state.value = '已暂停'
      else fail()
    })
  }

  function open(i: number, from = 0, autoplay = true, native = false) {
    if (!songs[i]) return
    clear()
    index.value = i
    start.value = native ? 0 : from
    position.value = from
    if (native) {
      nativeTarget = from
      audio.muted = true // Never play the beginning while waiting for the native seek.
    }
    consumed = false
    const params = new URLSearchParams({ id: song.value.id, start: String(start.value) })
    if (song.value.marker) params.set('marker', song.value.marker)
    record('load')
    audio.src = `/media/audio?${params}`
    listeners = new AbortController()
    const current = generation
    function on(event: string, fn: () => void) {
      audio.addEventListener(event, () => {
        if (current === generation && !consumed && audio.currentSrc === audio.src) fn()
      }, { signal: listeners.signal })
    }
    on('loadedmetadata', () => {
      if (nativeTarget !== undefined) {
        if (!audio.seekable.length || audio.seekable.end(audio.seekable.length - 1) < nativeTarget) {
          fail()
          return
        }
        try { audio.currentTime = nativeTarget } catch { fail() }
      }
    })
    on('seeked', () => {
      if (nativeTarget !== undefined) {
        if (Math.abs(audio.currentTime - nativeTarget) > 2) {
          audio.pause()
          fail()
          return
        }
        nativeTarget = undefined
        audio.muted = false
        if (!audio.paused && audio.readyState >= 3 && state.value !== '正在播放') {
          state.value = '正在播放'
          record('playing')
        }
      }
      sampleTime()
      record('seeked')
      checkpoint()
    })
    on('timeupdate', () => {
      sampleTime()
      if (active.value && performance.now() - lastSave >= 5000) checkpoint()
    })
    on('playing', () => {
      if (!audio.paused && nativeTarget === undefined && state.value !== '正在播放') {
        state.value = '正在播放'
        record('playing')
        checkpoint()
      }
    })
    on('waiting', () => {
      if (!audio.paused) { state.value = '正在缓冲'; record('waiting') }
    })
    on('pause', () => {
      if (audio.paused && !audio.ended && !audio.error && active.value) {
        state.value = '已暂停'
        record('paused')
        flush()
      }
    })
    on('error', () => { if (audio.error) fail() })
    on('ended', () => {
      if (!audio.ended || audio.error || state.value === '已暂停') return
      sampleTime()
      consumed = true
      // A truncated stream can produce a clean ended event. Don't skip tracks.
      if (position.value + 2 < song.value.duration) { fail(); return }
      record('ended')
      if (index.value + 1 < songs.length || loop.value) {
        record('next')
        open((index.value + 1) % songs.length)
      } else {
        record('complete')
        state.value = '已播完'
        position.value = song.value.duration
        checkpoint()
      }
    })
    if (autoplay) play()
    else state.value = '已暂停'
    checkpoint()
  }

  function toggle() {
    if (active.value) {
      ++attempt
      audio.pause()
      state.value = '已暂停'
      record('paused')
      flush()
    } else if (state.value === '已播完') open(0)
    else if (state.value === '播放失败' || !audio.hasAttribute('src')) {
      const from = Math.min(Math.floor(position.value), song.value.duration - 1)
      open(index.value, from, true, from > 0 && !offset.value)
    } else play()
  }

  function seek(seconds: number, resume = active.value) {
    preview.value = undefined
    warning.value = ''
    if (!Number.isFinite(seconds)) return
    const target = Math.max(0, Math.min(Math.floor(seconds), song.value.duration - 1))
    record('seek')
    // An offset stream has its own relative clock, even when cached. Never
    // apply the same absolute position again via currentTime on that stream.
    if (target === 0 || offset.value) { open(index.value, target, resume); return }
    for (let i = 0; i < audio.seekable.length; i++) {
      if (!audio.error && !consumed && target >= audio.seekable.start(i) && target <= audio.seekable.end(i)) {
        audio.currentTime = target
        position.value = target
        checkpoint()
        if (resume && audio.paused) play()
        return
      }
    }
    record('unavailable')
    warning.value = '当前音频无法定位到此处，可从头播放。'
  }

  const mediaSummary = useMediaSession(song, position, state, {
    play: () => { if (!active.value) toggle() },
    pause: () => { if (active.value) toggle() },
    previoustrack: () => open(index.value - 1),
    nexttrack: () => open(index.value + 1),
    seekto: seconds => seek(seconds),
  }, record)
  return { index, song, state, action, loop, start, position, preview, warning, open, toggle, seek, lines, mediaSummary }
}
