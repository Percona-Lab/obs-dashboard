// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ProductSwitcher from './ProductSwitcher.vue'
import type { Product } from '../types/api'

const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] }

describe('ProductSwitcher', () => {
  it('renders every product label and marks the selected one', () => {
    const w = mount(ProductSwitcher, { props: { products: [ppg, tools], selectedId: 'tools' } })
    expect(w.findAll('option').map(o => o.text())).toEqual(['PPG', 'Tools'])
    expect((w.find('select').element as HTMLSelectElement).value).toBe('tools')
  })

  it('emits select with the product id', async () => {
    const w = mount(ProductSwitcher, { props: { products: [ppg, tools], selectedId: 'ppg' } })
    await w.find('select').setValue('tools')
    expect(w.emitted('select')).toEqual([['tools']])
  })

  it('renders a single product as plain text, not a dropdown', () => {
    const w = mount(ProductSwitcher, { props: { products: [ppg], selectedId: 'ppg' } })
    expect(w.find('select').exists()).toBe(false)
    expect(w.find('[data-testid="product-switcher"]').text()).toBe('PPG')
  })

  it('renders nothing without products', () => {
    const w = mount(ProductSwitcher, { props: { products: [], selectedId: '' } })
    expect(w.find('[data-testid="product-switcher"]').exists()).toBe(false)
  })
})
