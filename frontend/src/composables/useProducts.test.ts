// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { useProducts, resetProductsForTests } from './useProducts'

const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))
const list = [
  { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] },
  { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] },
]

beforeEach(() => resetProductsForTests())
afterEach(() => vi.unstubAllGlobals())

describe('useProducts', () => {
  it('falls back to built-in PPG when the list is empty', () => {
    const { selected, isDefault } = useProducts()
    expect(selected.value).toEqual({ id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] })
    expect(isDefault.value).toBe(true)
  })
  it('loads products and selects by id', async () => {
    const fetchFn = vi.fn(() => json({ products: list }))
    vi.stubGlobal('fetch', fetchFn)
    const { load, products, selectedId, selected, isDefault } = useProducts()
    await load()
    expect(fetchFn).toHaveBeenCalledWith('/api/products', { signal: expect.any(AbortSignal) })
    expect(products.value).toHaveLength(2)
    expect(selected.value.id).toBe('ppg')
    selectedId.value = 'tools'
    expect(selected.value.id).toBe('tools')
    expect(isDefault.value).toBe(false)
  })
  it('resolves an unknown id to the first product', async () => {
    vi.stubGlobal('fetch', () => json({ products: list }))
    const { load, selectedId, selected, isDefault } = useProducts()
    await load()
    selectedId.value = 'nope'
    expect(selected.value.id).toBe('ppg')
    expect(isDefault.value).toBe(true)
  })
  it('keeps products when a fetch fails and never throws', async () => {
    vi.stubGlobal('fetch', () => json({ products: list }))
    const { load, products } = useProducts()
    await load()
    vi.stubGlobal('fetch', () => Promise.reject(new Error('down')))
    await expect(load()).resolves.toBeUndefined()
    vi.stubGlobal('fetch', () => json({}, 500))
    await expect(load()).resolves.toBeUndefined()
    expect(products.value).toHaveLength(2)
  })
  it('gives up after 5 seconds and keeps the list', async () => {
    vi.stubGlobal('fetch', () => json({ products: list }))
    const { load, products } = useProducts()
    await load()
    // A request that never answers: it settles only when its signal aborts.
    const timeout = new AbortController()
    const timeoutSpy = vi.spyOn(AbortSignal, 'timeout').mockReturnValue(timeout.signal)
    vi.stubGlobal('fetch', (_url: string, init: RequestInit) => new Promise((_resolve, reject) => {
      init.signal!.addEventListener('abort', () => reject(init.signal!.reason))
    }))
    let settled = false
    const pending = load().then(() => { settled = true })
    await Promise.resolve()
    expect(settled).toBe(false)
    expect(timeoutSpy).toHaveBeenCalledWith(5000)
    timeout.abort(new DOMException('timed out', 'TimeoutError'))
    await expect(pending).resolves.toBeUndefined()
    expect(products.value).toHaveLength(2)
    timeoutSpy.mockRestore()
  })
})
