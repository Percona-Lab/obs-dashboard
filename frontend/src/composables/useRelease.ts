import { ref, watch, type Ref } from 'vue'
import { handleUnauthorized } from './useAuth'
import { errorText } from './http'
import { useProducts } from './useProducts'
import { pruneDrafts } from './useChangelogDrafts'
import type { FreezeAction, HistoryPage, QAKindName, ReleaseAction, Snapshot, UnitFreeze, UnitRow } from '../types/release'

export const RELEASE_POLL_MS = 15_000
const CONFLICT_NOTICE = 'This release changed. The view has been refreshed.'
const BASE = '/api/release'

// The product every read is scoped to.
const { selected: selectedProduct } = useProducts()
const productQs = () => `product=${encodeURIComponent(selectedProduct.value.id)}`

// Module-level singleton, like useAuth.
const enabled = ref(false)
const snapshot = ref<Snapshot | null>(null)
const units = ref<UnitRow[]>([])
const unitsError = ref('')
// True once the first attempt to load the unit list has finished, either way.
const unitsLoaded = ref(false)
// True when the latest refresh of the releases failed.
const loadFailed = ref(false)
// The action in flight ('' when none): set when it is sent, cleared once the
// view has been refreshed after it, so a button can show it is working.
const pending = ref('')
const notice = ref('')
const busy = ref(false)
// The freeze state of every unit, read from OBS. null until the first successful load.
const freeze = ref<UnitFreeze[] | null>(null)
// '' on success; the message of the latest failed load otherwise (freeze keeps its last value).
const freezeError = ref('')

let timer: ReturnType<typeof setInterval> | undefined
let stopWatch: (() => void) | undefined
let removeVisibility: (() => void) | undefined
let refreshing: Promise<void> | null = null

// Resolves true when the status call completed (a 200, 401 or 404). A network
// error or 5xx leaves `enabled` unchanged and resolves false.
async function loadStatus(): Promise<boolean> {
  try {
    const res = await fetch(`${BASE}/status`)
    if (res.status === 401) { handleUnauthorized(); enabled.value = false; return true }
    if (res.status === 404) { enabled.value = false; return true }
    if (!res.ok) return false
    enabled.value = ((await res.json()) as { enabled?: boolean }).enabled === true
    return true
  } catch {
    return false
  }
}

let refreshSeq = 0

// A plain refresh shares a running one. `fresh` (used after a write) always
// starts a new GET, so the snapshot reflects the write. A response is applied
// only if no newer refresh started since it was sent.
function doRefresh(fresh = false): Promise<void> {
  if (refreshing && !fresh) return refreshing
  const mine = ++refreshSeq
  const p = (async () => {
    try {
      const res = await fetch(`${BASE}/releases?${productQs()}`)
      if (res.status === 401) { handleUnauthorized(); return }
      if (!res.ok) { if (mine === refreshSeq) loadFailed.value = true; return }
      const next = (await res.json()) as Snapshot
      if (mine === refreshSeq) {
        loadFailed.value = false
        snapshot.value = next
        pruneDrafts(next.releases ?? [])
      }
    } catch {
      // Keep the last snapshot; the next poll retries.
      if (mine === refreshSeq) loadFailed.value = true
    } finally {
      if (mine === refreshSeq) refreshing = null
    }
  })()
  refreshing = p
  return p
}

let freezeSeq = 0

// loadFreeze reads the freeze state. A failure keeps the last good state.
// Only the most recently started load writes the state, so a slow older
// response cannot overwrite a newer one.
async function loadFreeze(): Promise<void> {
  const mine = ++freezeSeq
  try {
    const res = await fetch(`${BASE}/freeze?${productQs()}`)
    if (res.status === 401) { handleUnauthorized(); return }
    if (!res.ok) { if (mine === freezeSeq) freezeError.value = await errorText(res); return }
    const units = ((await res.json()) as { units?: UnitFreeze[] }).units ?? []
    if (mine === freezeSeq) {
      freeze.value = units
      freezeError.value = ''
    }
  } catch {
    if (mine === freezeSeq) freezeError.value = 'Network error'
  }
}

let unitsSeq = 0

// Only the most recently started load writes, so a slow response for the
// previous product cannot overwrite the units of the current one.
async function loadUnits(): Promise<void> {
  const mine = ++unitsSeq
  try {
    const res = await fetch(`${BASE}/units?${productQs()}`)
    if (res.status === 401) { handleUnauthorized(); return }
    if (!res.ok) { if (mine === unitsSeq) unitsError.value = await errorText(res); return }
    const next = ((await res.json()) as { units: UnitRow[] }).units
    if (mine === unitsSeq) {
      units.value = next
      unitsError.value = ''
    }
  } catch {
    if (mine === unitsSeq) unitsError.value = 'Network error'
  } finally {
    if (mine === unitsSeq) unitsLoaded.value = true
  }
}

// send performs a write, then always refreshes the snapshot. Returns the
// response when it was ok, otherwise null with `notice` set. A 409 gets the
// "This release changed" notice, unless serverConflict is set: then the
// server's text is shown.
// What of a release is visible in the wizard and changes when an action took
// effect. undefined when the release is not in the snapshot.
function shown(id: string): string | undefined {
  const r = snapshot.value?.releases.find((x) => x.id === id)
  if (!r) return undefined
  return JSON.stringify([
    r.step, r.head_sha, r.cut?.state, r.sync_state, r.sync?.map((c) => c.state),
    r.qa?.state, r.qa?.skipped, r.qa?.lanes?.length, r.qa?.kinds?.map((k) => k.state), r.final?.state,
  ])
}

const SETTLE_POLL_MS = 3000
const SETTLE_MAX_MS = 90_000
const SETTLE_NOTICE = 'GitHub has not shown a change yet. The view keeps refreshing.'
const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

// settle keeps refreshing until the release looks different from `before`
// (GitHub can take a few seconds to show the effect of an action, for example
// the new run after a retry), or until SETTLE_MAX_MS has passed.
async function settle(id: string, before: string): Promise<void> {
  const deadline = Date.now() + SETTLE_MAX_MS
  while (shown(id) === before) {
    if (Date.now() >= deadline) { notice.value = SETTLE_NOTICE; return }
    await sleep(SETTLE_POLL_MS)
    await doRefresh(true)
  }
}

// `id` names the release the action is about, when it is one already shown:
// the action then stays pending until that release changes on screen.
async function send(what: string, method: string, path: string, body: unknown, id?: string, serverConflict = false): Promise<Response | null> {
  busy.value = true
  pending.value = what
  notice.value = ''
  const before = id === undefined ? undefined : shown(id)
  let ok = false
  try {
    const res = await fetch(`${BASE}${path}`, {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
    if (res.status === 401) handleUnauthorized()
    if (!res.ok) {
      notice.value = res.status === 409 && !serverConflict ? CONFLICT_NOTICE : await errorText(res)
    }
    ok = res.ok
    return res.ok ? res : null
  } catch {
    notice.value = 'Network error'
    return null
  } finally {
    await doRefresh(true)
    if (ok && id !== undefined && before !== undefined) await settle(id, before)
    busy.value = false
    pending.value = ''
  }
}

async function cut(unitIDs: string[]): Promise<string | null> {
  const res = await send('cut', 'POST', '/releases', { units: unitIDs })
  if (!res) return null
  try {
    return ((await res.json()) as { id: string }).id
  } catch {
    return null
  }
}

async function saveChangelog(id: string, head: string, unit: string, section: string): Promise<boolean> {
  return (await send('save-changelog', 'PUT', `/releases/${encodeURIComponent(id)}/changelog`, { head, unit, section }, id)) !== null
}

async function resetChangelog(id: string, head: string, unit: string): Promise<boolean> {
  return (await send('reset-changelog', 'POST', `/releases/${encodeURIComponent(id)}/changelog/reset`, { head, unit }, id)) !== null
}

async function act(id: string, action: ReleaseAction, head: string, confirmFailed = false, kinds?: QAKindName[]): Promise<boolean> {
  const body = kinds ? { head, confirm_failed: confirmFailed, kinds } : { head, confirm_failed: confirmFailed }
  return (await send(action, 'POST', `/releases/${encodeURIComponent(id)}/${action}`, body, id)) !== null
}

// setFreeze freezes or unfreezes the units on every instance, then reloads the freeze state.
async function setFreeze(action: FreezeAction, unitIDs: string[]): Promise<boolean> {
  const res = await send(action, 'POST', '/freeze', { action, units: unitIDs }, undefined, true)
  await loadFreeze()
  return res !== null
}

// rerunQa runs failed QA lanes again: the lane named lane, or every failed one when lane is ''.
async function rerunQa(id: string, head: string, lane: string): Promise<boolean> {
  return (await send('rerun-qa', 'POST', `/releases/${encodeURIComponent(id)}/rerun-qa`, { head, lane }, id)) !== null
}

// null on any failure, so callers can tell an error from an empty page.
async function loadHistory(page: number): Promise<HistoryPage | null> {
  try {
    const res = await fetch(`${BASE}/history?page=${page}&${productQs()}`)
    if (res.status === 401) { handleUnauthorized(); return null }
    if (!res.ok) return null
    const body = (await res.json()) as Partial<HistoryPage>
    return { rows: body.rows ?? [], more: body.more === true }
  } catch {
    return null
  }
}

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
    void doRefresh()
    void loadFreeze()
    timer = setInterval(() => { void doRefresh(); void loadFreeze() }, RELEASE_POLL_MS)
  }
  const stopActive = watch(active, sync)
  // Another product: drop what the old one showed and read the new one.
  const stopProduct = watch(() => selectedProduct.value.id, () => {
    refreshSeq++
    refreshing = null
    freezeSeq++
    unitsSeq++
    snapshot.value = null
    units.value = []
    freeze.value = null
    if (!active.value || document.visibilityState !== 'visible') return
    void doRefresh(true)
    void loadFreeze()
    void loadUnits()
  })
  stopWatch = () => { stopActive(); stopProduct() }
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

export function resetReleaseForTests(): void {
  stopPolling()
  refreshing = null
  refreshSeq = 0
  enabled.value = false
  snapshot.value = null
  units.value = []
  unitsError.value = ''
  unitsLoaded.value = false
  loadFailed.value = false
  pending.value = ''
  notice.value = ''
  busy.value = false
  freezeSeq = 0
  unitsSeq = 0
  freeze.value = null
  freezeError.value = ''
}

export function useRelease() {
  return {
    enabled, snapshot, units, unitsError, unitsLoaded, loadFailed, notice, busy, pending,
    freeze, freezeError,
    loadStatus, refresh: () => { const p = doRefresh(); void loadFreeze(); return p }, loadUnits,
    loadFreeze, setFreeze,
    start, stopPolling,
    cut, saveChangelog, resetChangelog, act, rerunQa, loadHistory,
  }
}
