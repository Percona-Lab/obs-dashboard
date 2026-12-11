// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { useRealtimeStream } from './useRealtimeStream'
import { useProducts, resetProductsForTests } from './useProducts'

class FakeES {
  static last: FakeES | null = null
  onopen: (() => void) | null = null
  onmessage: ((e: { data: string }) => void) | null = null
  onerror: (() => void) | null = null
  constructor() { FakeES.last = this }
  close() {}
}

const ppg = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] }
const respond = (products: unknown[]) =>
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ products }), { status: 200 })))

beforeEach(() => { resetProductsForTests(); vi.stubGlobal('EventSource', FakeES) })
afterEach(() => vi.unstubAllGlobals())

describe('useRealtimeStream products_changed', () => {
  it('reloads the product list and falls back to the default when the selected product is gone', async () => {
    const { load, products, selectedId, selected } = useProducts()
    respond([ppg, tools])
    await load()
    selectedId.value = 'tools'
    const w = mount(defineComponent({
      setup() {
        useRealtimeStream(ref([]), ref([]), ref([]), ref(''), () => {}, () => {})
        return () => h('div')
      },
    }))
    respond([ppg])
    FakeES.last!.onmessage!({ data: '{"type":"products_changed","data":null}' })
    await flushPromises()
    expect(fetch).toHaveBeenCalledWith('/api/products', { signal: expect.any(AbortSignal) })
    expect(products.value.map(p => p.id)).toEqual(['ppg'])
    expect(selected.value.id).toBe('ppg')
    w.unmount()
  })
})

describe('useRealtimeStream reconnect', () => {
  it('reloads the product list when the stream reconnects after an error', async () => {
    respond([ppg, tools])
    const { products } = useProducts()
    const w = mount(defineComponent({
      setup() {
        useRealtimeStream(ref([]), ref([]), ref([]), ref(''), () => {}, () => {})
        return () => h('div')
      },
    }))
    FakeES.last!.onerror!()
    respond([ppg, tools])
    FakeES.last!.onopen!()
    await flushPromises()
    expect(fetch).toHaveBeenCalledWith('/api/products', { signal: expect.any(AbortSignal) })
    expect(products.value.map(p => p.id)).toEqual(['ppg', 'tools'])
    w.unmount()
  })
})
