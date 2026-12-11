// @vitest-environment jsdom
import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import RebuildBarChart from './RebuildBarChart.vue'
import { useProducts, resetProductsForTests } from '../composables/useProducts'

const ppg = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel'] as never }
const tools = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['devel'] as never }
const bar = (project: string, count = 1) => ({ project, count, pct: 50 })
const bars = [
  bar('ppg:releases:17'), bar('ppg:staging:17'), bar('ppg:devel:17'),
  bar('tools:staging:1'), bar('PR:pr-9:ppg:staging:17'),
]
const mountChart = () => mount(RebuildBarChart, { props: { bars, windowLabel: '24h', accentOf: () => '#000' } })
const texts = (w: ReturnType<typeof mountChart>) => w.findAll('span.uppercase').map(s => s.text())

beforeEach(() => resetProductsForTests())

describe('RebuildBarChart sections', () => {
  it('two products: titled sections, each with its categories', () => {
    useProducts().products.value = [ppg, tools]
    const w = mountChart()
    expect(w.findAll('[data-testid="product-title"]').map(t => t.text())).toEqual(['PPG', 'Tools', 'Shared and PRs'])
    expect(texts(w)).toEqual(['Devel', 'Staging', 'Releases', 'Staging', 'PRs'])
  })

  it('one product: category titles and row order as before', () => {
    useProducts().products.value = [ppg]
    const w = mountChart()
    expect(w.findAll('[data-testid="product-title"]').map(t => t.text())).toEqual(['PPG', 'Shared and PRs'])
    expect(texts(w)).toEqual(['Devel', 'Staging', 'Releases', 'PRs'])
    expect(w.findAll('span.font-mono.truncate').map(s => s.text()).slice(0, 3))
      .toEqual(['ppg:devel:17', 'ppg:staging:17', 'ppg:releases:17'])
  })
})
