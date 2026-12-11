// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CveByImageView from './CveByImageView.vue'
import { resetProductsForTests, useProducts } from '../../composables/useProducts'

const img = (project: string) => ({ project, name: 'img', repo: 'images', base_os: '', critical: 1, high: 0, oldest_open_days: 2, avg_fix_hours: 0 })
const snapshot = {
  projects: [
    { project: 'ppg:releases:17', rebuilds: 0, images: [img('ppg:releases:17')] },
    { project: 'tools:releases:percona-release', rebuilds: 0, images: [img('tools:releases:percona-release')] },
    { project: 'PR:pr-9:ppg:staging:17', rebuilds: 0, images: [img('PR:pr-9:ppg:staging:17')] },
  ],
}

async function mountView(selected: string) {
  const { products, selectedId } = useProducts()
  products.value = [
    { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: [] },
    { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: [] },
  ]
  selectedId.value = selected
  const w = mount(CveByImageView)
  await flushPromises()
  return w
}

describe('CveByImageView', () => {
  beforeEach(() => {
    resetProductsForTests()
    vi.stubGlobal('fetch', vi.fn(async () => ({ ok: true, json: async () => snapshot })))
    vi.stubGlobal('EventSource', class { addEventListener() {} close() {} onmessage = null })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('shows only Tools rows when Tools is selected', async () => {
    const w = await mountView('tools')
    const text = w.text()
    expect(text).toContain('percona-release')
    expect(w.findAll('button[aria-controls^="cve-imgs-"]')).toHaveLength(1)
  })

  it('shows PPG rows, including its PR rows, when PPG is selected', async () => {
    const w = await mountView('ppg')
    const text = w.text()
    expect(text).not.toContain('percona-release')
    expect(w.findAll('button[aria-controls^="cve-imgs-"]')).toHaveLength(2)
  })
})
