import { ref, watch, type Ref, type WatchStopHandle } from 'vue'
import { handleUnauthorized } from './useAuth'
import { errorText } from './http'
import type { QaDashboard, QaMarkRequest } from '../types/qa'

export const QA_POLL_MS = 15_000
const BASE = '/api/qa'

// Module-level singleton, like useRelease.
const enabled = ref(false)
// True once a load that was not superseded has settled with an answer (enabled or not).
const loaded = ref(false)
const data = ref<QaDashboard | null>(null)
// '' on success; the message of the latest failed load otherwise (data keeps its last value).
const error = ref('')

let timer: ReturnType<typeof setInterval> | undefined
let stopWatch: WatchStopHandle | undefined
let removeVisibility: (() => void) | undefined
let loadSeq = 0

// A failed load keeps the last good data. Only the newest load writes state.
async function load(): Promise<void> {
  const mine = ++loadSeq
  try {
    const res = await fetch(BASE)
    if (!res.ok) { const msg = await errorText(res); if (mine === loadSeq) error.value = msg; return }
    const body = (await res.json()) as Partial<QaDashboard>
    if (mine !== loadSeq) return
    error.value = ''
    loaded.value = true
    if (body.enabled === true) {
      enabled.value = true
      data.value = body as QaDashboard
    } else {
      enabled.value = false
      data.value = null
    }
  } catch {
    if (mine === loadSeq) error.value = 'Network error'
  }
}

// write sends a change, throws the server's text on failure, then reloads.
async function write(method: string, path: string, body?: unknown): Promise<void> {
  let res: Response
  try {
    res = await fetch(`${BASE}${path}`, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new Error('Network error')
  }
  if (res.status === 401) handleUnauthorized()
  if (!res.ok) throw new Error(await errorText(res))
  await load()
}

const mark = (req: QaMarkRequest) => write('POST', '/known', req)
const clear = (id: number) => write('DELETE', `/known/${id}`)

function stop(): void {
  if (timer !== undefined) clearInterval(timer)
  timer = undefined
}

// start drives polling: every 15 s, only while `active` and the document is visible.
function start(active: Ref<boolean>): void {
  stopPolling()
  const sync = () => {
    stop()
    if (!active.value || document.visibilityState !== 'visible') return
    void load()
    timer = setInterval(() => { void load() }, QA_POLL_MS)
  }
  stopWatch = watch(active, sync)
  document.addEventListener('visibilitychange', sync)
  removeVisibility = () => document.removeEventListener('visibilitychange', sync)
  sync()
}

function stopPolling(): void {
  stop()
  stopWatch?.()
  stopWatch = undefined
  removeVisibility?.()
  removeVisibility = undefined
}

export function resetQaForTests(): void {
  stopPolling()
  loadSeq = 0
  enabled.value = false
  loaded.value = false
  data.value = null
  error.value = ''
}

export function useQa() {
  return { data, enabled, loaded, error, load, start, mark, clear }
}

// The tab to show: the QA tab is left only after a settled answer says the feature is off.
export function qaTabFallback(loaded: boolean, enabled: boolean, tab: string): string {
  return loaded && !enabled && tab === 'qa' ? 'overview' : tab
}
