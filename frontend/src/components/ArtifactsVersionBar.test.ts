// @vitest-environment jsdom
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ArtifactsVersionBar from './ArtifactsVersionBar.vue'
import { useProducts, resetProductsForTests } from '../composables/useProducts'
import { artifactsContexts } from '../lib/contexts'
import type { Product } from '../types/api'

const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] }

function mountBar(p: Product) {
  const contexts = artifactsContexts(p)
  return mount(ArtifactsVersionBar, {
    props: { version: 'x', availableVersions: ['x'], activeTab: 'packages', contexts, selectedContext: contexts[0] },
  })
}

beforeEach(() => resetProductsForTests())

describe('ArtifactsVersionBar', () => {
  it('captions the selector "Project" and shows the unit label in the badge', () => {
    const { products, selectedId } = useProducts()
    products.value = [ppg, tools]
    selectedId.value = 'tools'
    const w = mountBar(tools)
    expect(w.find('[data-row="version"] span').text()).toBe('Project')
    expect(w.find('[data-testid="unit-badge"]').text()).toBe('Tool')
  })

  it('uses the same caption for the default product', () => {
    const w = mountBar(ppg)
    expect(w.find('[data-row="version"] span').text()).toBe('Project')
    expect(w.find('[data-testid="unit-badge"]').text()).toBe('PostgreSQL')
  })
})
