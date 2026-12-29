import { onBeforeUnmount, ref, toRaw } from 'vue'
import type { Report } from './player'
import type { Entry } from './observations'

export type Cursor = { index: number; position: number; loop: boolean; finished: boolean; events?: Entry[] }
type Queue = { scope: string; version: string; report: Report }
type Progress = Cursor & { version: string; updated: number }
const table = 'samples'

function connect(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('subsonic-car-m0', 1)
    let timedOut = false
    const timeout = window.setTimeout(() => { timedOut = true; reject() }, 1800)
    request.onupgradeneeded = () => request.result.createObjectStore(table)
    request.onsuccess = () => {
      clearTimeout(timeout)
      if (timedOut) request.result.close()
      else resolve(request.result)
    }
    request.onerror = () => { clearTimeout(timeout); reject() }
  })
}

function valid(queue: Queue, cursor: Progress, scope: string) {
  const songs = queue?.report?.songs
  const caps = queue?.report?.capabilities
  return queue?.scope === scope && typeof queue.version === 'string' && cursor?.version === queue.version &&
    typeof caps?.transcodeOffset === 'boolean' && typeof caps?.transcoding === 'boolean' &&
    Array.isArray(songs) && songs.length >= 1 && songs.length <= 3 &&
    songs.every(s => s && typeof s.id === 'string' && s.id && typeof s.title === 'string' &&
      typeof s.artist === 'string' && typeof s.suffix === 'string' && Number.isSafeInteger(s.duration) && s.duration > 0 &&
      typeof s.marker === 'string' && /^\d+\.(true|false)\.[0-9a-f]{32}$/.test(s.marker)) &&
    Number.isInteger(cursor.index) && !!songs[cursor.index] && Number.isFinite(cursor.position) &&
    cursor.position >= 0 && cursor.position <= songs[cursor.index].duration && typeof cursor.loop === 'boolean' &&
    typeof cursor.finished === 'boolean' && Number.isFinite(cursor.updated)
}

// One active device and queue per origin. A versioned cursor prevents a stale
// tab from applying its progress to a replacement queue.
export function useSnapshot(scope: string) {
  const notice = ref('')
  let db: IDBDatabase | undefined
  let disposed = false
  let version = ''
  function unavailable() {
    db?.close()
    db = undefined
    notice.value = '本机存储不可用，本次仅在内存中播放，刷新后可能无法恢复。'
  }
  onBeforeUnmount(() => { disposed = true; db?.close(); db = undefined })

  async function read() {
    try {
      const connection = await connect()
      if (disposed) { connection.close(); return }
      db = connection
      db.onversionchange = unavailable
      const tx = db.transaction(table, 'readwrite')
      const store = tx.objectStore(table)
      const q = store.get('queue')
      const p = store.get('progress')
      return await new Promise<{ report: Report; cursor: Cursor } | undefined>((resolve, reject) => {
        tx.onabort = () => reject()
        p.onsuccess = () => {
          if (valid(q.result, p.result, scope)) {
            version = q.result.version
            resolve({ report: q.result.report, cursor: p.result })
          } else {
            if (q.result || p.result) {
              store.clear()
              notice.value = '本机记录已失效，请重新选曲。'
            }
            resolve(undefined)
          }
        }
      })
    } catch { unavailable() }
  }

  function write(cursor?: Cursor, report?: Report) {
    if (!db) return
    try {
      const tx = db.transaction(table, 'readwrite')
      tx.onabort = unavailable
      const store = tx.objectStore(table)
      if (!cursor) { version = ''; store.clear(); return }
      if (report) {
        version = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-')
        store.put({ scope, version, report: toRaw(report) }, 'queue')
      }
      const progress: Progress = { ...cursor, version, updated: Date.now() }
      if (report) store.put(progress, 'progress')
      else {
        const check = store.get('progress')
        check.onsuccess = () => {
          if (check.result?.version === progress.version) store.put(progress, 'progress')
        }
      }
    } catch { unavailable() }
  }
  return { read, write, notice }
}

export async function forgetSnapshot() {
  try {
    const db = await connect()
    db.transaction(table, 'readwrite').objectStore(table).clear()
    db.close()
  } catch { /* A new session never displays another device's snapshot. */ }
}
