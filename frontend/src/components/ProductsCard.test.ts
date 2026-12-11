// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ProductsCard from './ProductsCard.vue'
import { useAuth, resetAuthForTests } from '../composables/useAuth'
import { useProducts, resetProductsForTests } from '../composables/useProducts'

const two = [
  { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel'] },
  { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['devel'] },
]
type Handler = (url: string, init?: RequestInit) => Response
let handler: Handler
let fetchFn: ReturnType<typeof vi.fn>

const writes = () => fetchFn.mock.calls.filter(([, init]) => (init as RequestInit | undefined)?.method)
const ok = (status: number) => new Response(status === 204 ? null : '{}', { status })
const listResponse = (list: unknown[]) => new Response(JSON.stringify({ products: list }), { status: 200 })

beforeEach(() => {
  resetAuthForTests()
  resetProductsForTests()
  useAuth().user.value = 'alice@percona.com'
  useProducts().products.value = structuredClone(two) as never
  handler = () => listResponse(two)
  fetchFn = vi.fn((url: string, init?: RequestInit) => Promise.resolve(handler(url, init)))
  vi.stubGlobal('fetch', fetchFn)
})
afterEach(() => vi.unstubAllGlobals())

const mountCard = () => mount(ProductsCard)

describe('ProductsCard', () => {
  it('lists label, id and unit label per product', () => {
    const rows = mountCard().findAll('[data-testid="product-row"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('PPG')
    expect(rows[0].text()).toContain('ppg')
    expect(rows[0].text()).toContain('PostgreSQL')
  })

  it('disables first up, last down, and Remove for the last product', async () => {
    const w = mountCard()
    const rows = w.findAll('[data-testid="product-row"]')
    expect(rows[0].find('[data-testid="up"]').attributes('disabled')).toBeDefined()
    expect(rows[0].find('[data-testid="down"]').attributes('disabled')).toBeUndefined()
    expect(rows[1].find('[data-testid="down"]').attributes('disabled')).toBeDefined()
    expect(rows[0].find('[data-testid="remove"]').attributes('disabled')).toBeUndefined()
    useProducts().products.value = [two[0]] as never
    await flushPromises()
    expect(w.find('[data-testid="remove"]').attributes('disabled')).toBeDefined()
  })

  it('moves a product and reloads the list', async () => {
    const w = mountCard()
    handler = (_url, init) => init?.method ? ok(204) : listResponse(two)
    await w.findAll('[data-testid="product-row"]')[1].find('[data-testid="up"]').trigger('click')
    await flushPromises()
    const [url, init] = writes()[0]
    expect(url).toBe('/api/settings/products/tools/move')
    expect(JSON.parse((init as RequestInit).body as string)).toEqual({ direction: 'up' })
    expect(fetchFn.mock.calls.some(([u, i]) => u === '/api/products' && !(i as RequestInit | undefined)?.method)).toBe(true)
  })

  it('adds a product, clears the form and reloads', async () => {
    const w = mountCard()
    handler = (_u, init) => init?.method ? ok(201) : listResponse(two)
    await w.find('[data-testid="add-id"]').setValue('new')
    await w.find('[data-testid="add-label"]').setValue('New')
    await w.find('[data-testid="add-unit"]').setValue('Thing')
    await w.find('[data-testid="add-form"]').trigger('submit')
    await flushPromises()
    const [url, init] = writes()[0]
    expect(url).toBe('/api/settings/products')
    expect(JSON.parse((init as RequestInit).body as string)).toEqual({ id: 'new', label: 'New', unit_label: 'Thing' })
    expect((w.find('[data-testid="add-id"]').element as HTMLInputElement).value).toBe('')
    expect(w.find('[data-testid="add-error"]').exists()).toBe(false)
  })

  it('shows the server reason and keeps the fields on a 409', async () => {
    const w = mountCard()
    handler = (_u, init) => init?.method ? new Response('product id already exists\n', { status: 409 }) : listResponse(two)
    await w.find('[data-testid="add-id"]').setValue('ppg')
    await w.find('[data-testid="add-label"]').setValue('Dup')
    await w.find('[data-testid="add-unit"]').setValue('X')
    await w.find('[data-testid="add-form"]').trigger('submit')
    await flushPromises()
    expect(w.find('[data-testid="add-error"]').text()).toBe('product id already exists')
    expect((w.find('[data-testid="add-id"]').element as HTMLInputElement).value).toBe('ppg')
    expect((w.find('[data-testid="add-label"]').element as HTMLInputElement).value).toBe('Dup')
  })

  it('edits label and unit label with a read-only id', async () => {
    const w = mountCard()
    handler = (_u, init) => init?.method ? ok(200) : listResponse(two)
    await w.findAll('[data-testid="product-row"]')[1].find('[data-testid="edit"]').trigger('click')
    const id = w.find('[data-testid="edit-id"]')
    expect(id.attributes('readonly')).toBeDefined()
    await w.find('[data-testid="edit-label"]').setValue('Tools 2')
    await w.find('[data-testid="edit-unit"]').setValue('Utility')
    await w.find('[data-testid="edit-form"]').trigger('submit')
    await flushPromises()
    const [url, init] = writes()[0]
    expect(url).toBe('/api/settings/products/tools')
    expect((init as RequestInit).method).toBe('PUT')
    expect(JSON.parse((init as RequestInit).body as string)).toEqual({ label: 'Tools 2', unit_label: 'Utility' })
    expect(w.find('[data-testid="edit-form"]').exists()).toBe(false)
  })

  it('removes only after confirmation', async () => {
    const w = mountCard()
    handler = (_u, init) => init?.method ? ok(204) : listResponse(two)
    const spy = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    const btn = w.findAll('[data-testid="product-row"]')[1].find('[data-testid="remove"]')
    await btn.trigger('click')
    await flushPromises()
    expect(spy).toHaveBeenCalledWith('Remove Tools? Its builds and artifacts are hidden, not deleted.')
    expect(writes()).toHaveLength(0)
    await btn.trigger('click')
    await flushPromises()
    const [url, init] = writes()[0]
    expect(url).toBe('/api/settings/products/tools')
    expect((init as RequestInit).method).toBe('DELETE')
    spy.mockRestore()
  })

  it('shows no button or form when signed out', () => {
    useAuth().user.value = null
    const w = mountCard()
    expect(w.findAll('[data-testid="product-row"]')).toHaveLength(2)
    expect(w.find('button').exists()).toBe(false)
    expect(w.find('form').exists()).toBe(false)
    expect(w.find('input').exists()).toBe(false)
  })
})
