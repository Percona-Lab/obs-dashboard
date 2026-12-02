// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { ref, nextTick } from 'vue'
import { useQa, resetQaForTests, qaTabFallback } from './useQa'
import { useAuth, resetAuthForTests } from './useAuth'
import type { QaMarkRequest } from '../types/qa'

const dash = { enabled: true, generated_at: '2026-11-30T00:00:00Z', refreshed_at: null, schedule: [], warnings: [], active: [], majors: [], failures: [], details: {}, passing_marks: [], unseen_marks: [] }
const json = (b: unknown, status = 200) => new Response(JSON.stringify(b), { status })
const req: QaMarkRequest = {
  key: { pipeline: 'p', project: 'x', component: 'c', name: '', label: 'l', old_major: '' },
  major: '18', all_majors: false, ticket: 'PG-1', title: 't',
}
type Call = [string, RequestInit?]

beforeEach(() => { vi.useFakeTimers(); resetAuthForTests(); resetQaForTests() })
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals() })

describe('useQa', () => {
  it('load fills data and enabled', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(json(dash))))
    const qa = useQa()
    await qa.load()
    expect(qa.enabled.value).toBe(true)
    expect(qa.data.value?.generated_at).toBe(dash.generated_at)
    expect(qa.error.value).toBe('')
  })

  it('load with the feature off leaves data null', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(json({ enabled: false }))))
    const qa = useQa()
    await qa.load()
    expect(qa.enabled.value).toBe(false)
    expect(qa.data.value).toBeNull()
  })

  it('a failed fetch keeps the previous data and sets error', async () => {
    const f = vi.fn().mockResolvedValueOnce(json(dash)).mockResolvedValueOnce(new Response('boom', { status: 500 }))
    vi.stubGlobal('fetch', f)
    const qa = useQa()
    await qa.load()
    await qa.load()
    expect(qa.data.value?.generated_at).toBe(dash.generated_at)
    expect(qa.enabled.value).toBe(true)
    expect(qa.error.value).toBe('boom')
    f.mockRejectedValueOnce(new Error('net'))
    await qa.load()
    expect(qa.data.value).not.toBeNull()
    expect(qa.error.value).toBe('Network error')
  })

  it('polls every 15s only while active', async () => {
    const f = vi.fn(() => Promise.resolve(json(dash)))
    vi.stubGlobal('fetch', f)
    const active = ref(true)
    useQa().start(active)
    await vi.advanceTimersByTimeAsync(0)
    expect(f).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(15000)
    expect(f).toHaveBeenCalledTimes(2)
    active.value = false
    await nextTick()
    await vi.advanceTimersByTimeAsync(30000)
    expect(f).toHaveBeenCalledTimes(2)
  })

  it('does not poll while the document is hidden', async () => {
    const f = vi.fn(() => Promise.resolve(json(dash)))
    vi.stubGlobal('fetch', f)
    const vis = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    useQa().start(ref(true))
    await vi.advanceTimersByTimeAsync(30000)
    expect(f).toHaveBeenCalledTimes(0)
    vis.mockRestore()
  })

  it('mark POSTs then reloads; clear DELETEs then reloads', async () => {
    const f = vi.fn((_url: string, init?: RequestInit) =>
      Promise.resolve(init?.method === 'POST' || init?.method === 'DELETE' ? new Response(null, { status: 204 }) : json(dash)))
    vi.stubGlobal('fetch', f)
    const qa = useQa()
    await qa.mark(req)
    let calls = f.mock.calls as unknown as Call[]
    expect(calls[0][0]).toBe('/api/qa/known')
    expect(calls[0][1]?.method).toBe('POST')
    expect(JSON.parse(calls[0][1]?.body as string)).toEqual(req)
    expect(calls[1][0]).toBe('/api/qa')
    await qa.clear(7)
    calls = f.mock.calls as unknown as Call[]
    expect(calls[2][0]).toBe('/api/qa/known/7')
    expect(calls[2][1]?.method).toBe('DELETE')
    expect(calls[3][0]).toBe('/api/qa')
  })

  it('mark rejects with the server text on a non-2xx', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('bad ticket', { status: 400 }))))
    await expect(useQa().mark(req)).rejects.toThrow('bad ticket')
  })

  it('a 401 on mark calls handleUnauthorized', async () => {
    const auth = useAuth()
    auth.user.value = 'a@b.c'
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('no', { status: 401 }))))
    await expect(useQa().mark(req)).rejects.toThrow()
    expect(auth.signedIn.value).toBe(false)
  })

  it('loaded is true after an enabled or disabled answer, not after a failure', async () => {
    const qa = useQa()
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('boom', { status: 500 }))))
    await qa.load()
    expect(qa.loaded.value).toBe(false)
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(json({ enabled: false }))))
    await qa.load()
    expect(qa.loaded.value).toBe(true)
    expect(qa.enabled.value).toBe(false)
  })

  it('a superseded first load does not hide the settled second one', async () => {
    let first!: (r: Response) => void
    const f = vi.fn()
      .mockImplementationOnce(() => new Promise<Response>((r) => { first = r }))
      .mockImplementationOnce(() => Promise.resolve(json(dash)))
    vi.stubGlobal('fetch', f)
    const qa = useQa()
    const p1 = qa.load()
    const p2 = qa.load()
    await p2
    first(json(dash))
    await p1
    expect(qa.loaded.value).toBe(true)
    expect(qa.enabled.value).toBe(true)
  })

  it('qaTabFallback leaves qa only once a load settled with the feature off', () => {
    expect(qaTabFallback(true, true, 'qa')).toBe('qa')
    expect(qaTabFallback(true, false, 'qa')).toBe('overview')
    expect(qaTabFallback(false, false, 'qa')).toBe('qa')
    expect(qaTabFallback(true, false, 'builds')).toBe('builds')
  })
})
