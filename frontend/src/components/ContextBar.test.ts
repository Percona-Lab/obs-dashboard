// @vitest-environment jsdom
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ContextBar from './ContextBar.vue'
import { useProducts, resetProductsForTests } from '../composables/useProducts'
import { boardContexts } from '../lib/contexts'
import type { Product } from '../types/api'

const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] }

function mountBar(p: Product) {
  const contexts = boardContexts(p)
  return mount(ContextBar, {
    props: {
      version: '', updatedAt: null, refreshing: false, activeTags: [], contexts,
      selectedContext: contexts[contexts.length - 1], availableVersions: ['percona-release'], activeInstances: [],
    },
  })
}

beforeEach(() => resetProductsForTests())

describe('ContextBar product scoping', () => {
  it('shows the unit label of the selected product in the badge and a fixed selector caption', () => {
    const { products, selectedId } = useProducts()
    products.value = [ppg, tools]
    selectedId.value = 'tools'
    const w = mountBar(tools)
    expect(w.find('[data-testid="unit-badge"]').text()).toBe('Tool')
    expect(w.find('[data-row="version"] span').text()).toBe('Project')
  })

  it('shows PostgreSQL for the default product', () => {
    const w = mountBar(ppg)
    expect(w.find('[data-testid="unit-badge"]').text()).toBe('PostgreSQL')
  })

  it('offers no tag chip for a product id', () => {
    useProducts().products.value = [ppg, tools]
    const chips = mountBar(ppg).findAll('[data-testid="tag-chip"]').map(b => b.text())
    expect(chips).toEqual(['Common', 'Container', 'Tarball'])
  })
})
