<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { forgetSnapshot } from './snapshot'

type State = 'http' | 'checking' | 'unpaired' | 'paired' | 'offline'
const state = ref<State>(location.protocol === 'https:' ? 'checking' : 'http')
const deviceId = ref('')
const scope = ref('')
const code = ref('')
const message = ref('')
const busy = ref(false)
const confirming = ref(false)
const input = ref<HTMLInputElement>()
let pending: AbortController | undefined

async function request(action: 'session' | 'pair' | 'logout', body?: string) {
  const controller = new AbortController()
  pending = controller
  const timeout = window.setTimeout(() => controller.abort(), 10000)
  try {
    return await fetch(`/api/${action}`, {
      method: body ? 'POST' : 'GET', body,
      headers: body ? { 'Content-Type': 'application/json' } : {},
      cache: 'no-store', credentials: 'same-origin', redirect: 'error', signal: controller.signal,
    })
  } finally {
    clearTimeout(timeout)
  }
}

async function check(action: 'session' | 'pair' | 'logout' = 'session') {
  if (busy.value || state.value === 'http') return
  if (action === 'pair' && !/^[0-9]{8}$/.test(code.value)) {
    message.value = '请输入 8 位数字配对码。'
    input.value?.focus()
    return
  }
  const wasPaired = state.value === 'paired'
  busy.value = true
  confirming.value = false
  message.value = ''
  try {
    if (action !== 'session') {
      const body = action === 'pair' ? JSON.stringify({ code: code.value }) : '{}'
      code.value = ''
      const response = await request(action, body)
      if (action === 'logout' && (response.status === 204 || response.status === 401)) {
        deviceId.value = ''
        state.value = 'unpaired'
        void forgetSnapshot()
        message.value = '已解除本机授权。'
        return
      }
      if (response.status !== 204) {
        if (response.status === 403) message.value = '访问地址不匹配，请检查服务器的 PUBLIC_ORIGIN。'
        else if (response.status === 429) message.value = '尝试次数过多，请 1 分钟后再试。'
        else if (response.status === 401) message.value = '配对码错误或已失效，请核对或生成新码。'
        else throw new Error()
        return
      }
    }
    // Confirm the browser actually retained the Secure cookie before unlocking.
    const response = await request('session')
    if (response.status === 401) {
      const error = await response.json()
      if (wasPaired || error.code === 'expired') void forgetSnapshot()
      deviceId.value = ''
      state.value = 'unpaired'
      if (action === 'pair') message.value = '未能保留授权，请允许 Cookie 后生成新码。'
      else if (wasPaired || error.code === 'expired') message.value = '授权已失效，请重新配对。'
      return
    }
    if (!response.ok) throw new Error()
    const data = await response.json()
    if (!/^[a-f0-9]{16}$/.test(data.deviceId)) throw new Error()
    if (!/^(?:[a-f0-9]{32}|unconfigured)$/.test(data.libraryId)) throw new Error()
    scope.value = `${data.deviceId}:${data.libraryId}`
    deviceId.value = data.deviceId
    state.value = 'paired'
    code.value = ''
  } catch {
    deviceId.value = ''
    state.value = 'offline'
    message.value = action === 'logout' ? '无法确认解绑结果，请重新检查授权。' : '无法确认授权，请检查连接后重试。'
  } finally {
    busy.value = false
  }
}

function expire() {
  void forgetSnapshot()
  deviceId.value = ''
  confirming.value = false
  state.value = 'unpaired'
  message.value = '授权已失效，请重新配对。'
}

function resume() {
  if (document.visibilityState === 'visible' && state.value !== 'unpaired') void check()
}
function restore(event: PageTransitionEvent) {
  if (event.persisted) resume()
}
onMounted(() => {
  void check()
  document.addEventListener('visibilitychange', resume)
  window.addEventListener('pageshow', restore)
})
onUnmounted(() => {
  pending?.abort()
  document.removeEventListener('visibilitychange', resume)
  window.removeEventListener('pageshow', restore)
})
</script>

<template>
  <p v-if="state === 'http'" class="notice">当前仅供本机检测。设备配对请使用受信任的 HTTPS 地址。</p>
  <section v-else class="pairing" aria-label="设备授权" :aria-busy="busy">
    <div v-if="state === 'paired'" class="row">
      <div>
        <h2>{{ confirming ? '确认解除本机授权？' : '本机已配对' }}</h2>
        <p>{{ confirming ? '再次使用需要新的配对码。' : `设备 ID · ${deviceId}` }}</p>
      </div>
      <div class="actions">
        <template v-if="confirming">
          <button type="button" @click="confirming = false">取消</button>
          <button type="button" class="primary" @click="check('logout')">确认解绑</button>
        </template>
        <button v-else type="button" :disabled="busy" @click="confirming = true">解绑本机</button>
      </div>
    </div>
    <form v-else-if="state === 'unpaired'" class="row" @submit.prevent="check('pair')">
      <div>
        <h2>配对这台设备</h2>
        <p id="pair-help">停车后输入管理员生成的 8 位数字码，5 分钟内有效。</p>
      </div>
      <div class="actions">
        <input ref="input" v-model="code" aria-label="一次性配对码" aria-describedby="pair-help"
          type="password" inputmode="numeric" autocomplete="one-time-code" maxlength="8"
          placeholder="8 位配对码" :disabled="busy" />
        <button class="primary" type="submit" :disabled="busy">{{ busy ? '配对中' : '配对' }}</button>
      </div>
    </form>
    <div v-else-if="state === 'offline'" class="row">
      <h2>暂时无法连接授权服务</h2>
      <button type="button" :disabled="busy" @click="check()">重试</button>
    </div>
    <h2 v-else>正在检查设备授权…</h2>
    <p v-if="message" role="status" class="feedback">{{ message }}</p>
  </section>
  <slot v-if="state === 'paired'" :key="scope" :scope="scope" :expire="expire" />
</template>

<style scoped>
.notice { margin-top: 16px; }
.pairing { margin-top: 20px; }
.row, .actions { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.row { justify-content: space-between; }
.actions { gap: 8px; max-width: 100%; }
h2 { color: inherit; margin: 0; font-size: 22px; }
p { margin: 4px 0 0; overflow-wrap: anywhere; }
.feedback { margin-top: 12px; color: var(--accent); }
input, button {
  box-sizing: border-box;
  min-height: 56px;
  border-radius: 10px;
  font: inherit;
  color: inherit;
  padding: 0 16px;
  border: 1px solid var(--line);
  background: transparent;
}
input { min-width: 0; width: 194px; max-width: 100%; border-color: var(--muted); letter-spacing: 4px; }
input::placeholder { color: var(--muted); letter-spacing: normal; }
button { cursor: pointer; font-weight: 600; min-width: 88px; color: var(--accent); }
.primary { background: var(--accent); color: var(--panel); border: none; }
:focus-visible { outline: 3px solid var(--accent); outline-offset: 3px; }
:disabled { opacity: .65; cursor: wait; }
@media (max-width: 440px) {
  .pairing { padding: 16px; }
  .actions { width: 100%; }
  input { flex: 1 1 144px; }
}
</style>
