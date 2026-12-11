// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ArtifactsPanel from './ArtifactsPanel.vue'
import { resetProductsForTests, useProducts } from '../composables/useProducts'
import { artifactsContexts } from '../lib/contexts'
import type { Product } from '../types/api'

const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging', 'releases'] }

describe('ArtifactsPanel releases for a non-default product', () => {
  const urls: string[] = []
  beforeEach(() => {
    resetProductsForTests()
    urls.length = 0
    vi.stubGlobal('fetch', vi.fn(async (url: string) => {
      urls.push(url)
      if (url.endsWith('/_/packages')) {
        return { ok: true, json: async () => [{ project: 'tools:releases:percona-release', name: 'percona-release' }] }
      }
      return { ok: true, json: async () => ({ rpm: [], deb: [], packages: [], containers: [], tarballs: [] }) }
    }))
  })
  afterEach(() => vi.unstubAllGlobals())

  it('derives the unit and requests its artifacts', async () => {
    const { products, selectedId } = useProducts()
    products.value = [ppg, tools]
    selectedId.value = 'tools'
    const contexts = artifactsContexts(tools)
    const releases = contexts[contexts.length - 1]
    const w = mount(ArtifactsPanel, {
      props: { artifactsContexts: contexts, artifactsContext: releases, artifactsVersion: '', artifactsTab: 'packages' },
    })
    await flushPromises()
    expect(w.emitted('update:artifactsVersion')?.[0]).toEqual(['percona-release'])
    await w.setProps({ artifactsVersion: 'percona-release' })
    await flushPromises()
    expect(urls.some(u => u.startsWith('/api/releases/tools/percona-release/'))).toBe(true)
  })
})
