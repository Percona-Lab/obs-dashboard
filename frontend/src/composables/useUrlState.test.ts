// @vitest-environment jsdom
import { describe, it, expect, afterEach } from 'vitest'
import { computed, defineComponent, h, nextTick, ref } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { useUrlState, type MainTab } from './useUrlState'
import { artifactsContexts, boardContexts, stagingContext } from '../lib/contexts'
import type { Context, Product } from '../types/api'
import type { WindowKey } from '../types/overview'
import type { CveView } from '../types/cveReport'

const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }
const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging'] }
const pr = (n: number): Context => ({ label: `PR #${n}`, apiBase: `/api/pr/pr-${n}`, prefix: `PR:pr-${n}` })

let wrapper: VueWrapper | null = null
afterEach(() => { wrapper?.unmount(); wrapper = null })

// Mounts useUrlState on the given query string. `ids` is the loaded product
// list (empty = not loaded yet); contexts follow the selected product.
async function setup(search: string, opts: { ids?: string[]; prLoaded?: boolean; prs?: Context[] } = {}) {
  history.replaceState(null, '', search ? `/?${search}` : '/')
  const all = [ppg, tools]
  const productIds = ref(opts.ids ?? ['ppg', 'tools'])
  const productId = ref('')
  const product = computed(() => all.find(p => p.id === productId.value && productIds.value.includes(p.id)) ?? ppg)
  const prContexts = ref<Context[]>(opts.prs ?? [])
  const state = {
    mainTab: ref<MainTab>('overview'),
    boardCtx: ref<Context>(stagingContext(ppg)),
    version: ref(''),
    activeTags: ref<string[]>([]),
    artifactsCtx: ref<Context>(stagingContext(ppg)),
    artifactsVersion: ref(''),
    artifactsTab: ref<'packages' | 'containers' | 'tarballs'>('packages'),
    boardContexts: computed(() => [...boardContexts(product.value), ...prContexts.value]),
    artifactsContexts: computed(() => [...artifactsContexts(product.value), ...prContexts.value]),
    overviewWindow: ref<WindowKey>('24h'),
    activeInstances: ref<string[]>([]),
    cveView: ref<CveView>('staging'),
    qaMajor: ref(''),
    productId,
    productIds,
    prContextsLoaded: ref(opts.prLoaded ?? true),
  }
  wrapper = mount(defineComponent({ setup() { useUrlState(state); return () => h('div') } }))
  await nextTick()
  return { ...state, prContexts }
}

const url = () => window.location.search

describe('useUrlState for the default product', () => {
  it('round-trips a PPG url unchanged', async () => {
    const s = await setup('tab=board&ctx=devel&version=17&tags=container&actx=releases&aversion=18&sub=containers')
    expect(s.mainTab.value).toBe('board')
    expect(s.boardCtx.value.prefix).toBe('ppg:devel')
    expect(s.version.value).toBe('17')
    expect(s.activeTags.value).toEqual(['container'])
    expect(s.artifactsCtx.value.prefix).toBe('ppg:releases')
    expect(s.artifactsVersion.value).toBe('18')
    expect(url()).toBe('?tab=board&ctx=devel&version=17&tags=container&actx=releases&aversion=18&sub=containers')
  })

  it('writes no params for the default state', async () => {
    await setup('')
    expect(url()).toBe('')
  })

  it('resolves a PR context once the PR contexts load', async () => {
    const s = await setup('tab=board&ctx=pr-106', { prLoaded: false })
    expect(s.boardCtx.value.prefix).toBe('ppg:staging')
    s.prContexts.value = [pr(106)]
    s.prContextsLoaded.value = true
    await nextTick()
    expect(s.boardCtx.value.prefix).toBe('PR:pr-106')
    expect(url()).toBe('?tab=board&ctx=pr-106')
  })

  it('resolves a PR context that is already loaded', async () => {
    const s = await setup('ctx=pr-106', { prs: [pr(106)] })
    expect(s.boardCtx.value.prefix).toBe('PR:pr-106')
  })
})

describe('product param round trip', () => {
  it('selects the product from the URL and keeps it there', async () => {
    const s = await setup('tab=board&product=tools')
    expect(s.productId.value).toBe('tools')
    expect(s.boardCtx.value.prefix).toBe('tools:staging')
    expect(s.artifactsCtx.value.prefix).toBe('tools:staging')
    expect(url()).toBe('?tab=board&product=tools')
  })

  it('omits the param for the default product', async () => {
    const s = await setup('tab=board&product=ppg')
    expect(s.boardCtx.value.prefix).toBe('ppg:staging')
    expect(url()).toBe('?tab=board')
    s.productId.value = 'tools'
    await nextTick()
    expect(url()).toBe('?tab=board&product=tools')
    s.productId.value = 'ppg'
    await nextTick()
    expect(url()).toBe('?tab=board')
  })

  it('keeps version and context from the URL for a non-default product', async () => {
    const s = await setup('tab=artifacts&product=tools&version=percona-release&actx=releases&aversion=percona-release')
    expect(s.version.value).toBe('percona-release')
    expect(s.artifactsVersion.value).toBe('percona-release')
    expect(s.artifactsCtx.value.prefix).toBe('tools:releases')
  })

  it('waits for the product list before reading the URL', async () => {
    const s = await setup('tab=board&product=tools&ctx=devel&version=3', { ids: [] })
    expect(s.mainTab.value).toBe('overview')
    expect(url()).toBe('?tab=board&product=tools&ctx=devel&version=3')
    s.productIds.value = ['ppg', 'tools']
    await nextTick()
    expect(s.mainTab.value).toBe('board')
    expect(s.productId.value).toBe('tools')
    expect(s.version.value).toBe('3')
    // tools has no devel tier: falls back to its staging.
    expect(s.boardCtx.value.prefix).toBe('tools:staging')
    expect(url()).toBe('?tab=board&version=3&product=tools')
  })
})

describe('unknown product falls back', () => {
  it('selects the default and removes the param', async () => {
    const s = await setup('tab=board&product=nope')
    expect(s.productId.value).toBe('')
    expect(s.boardCtx.value.prefix).toBe('ppg:staging')
    expect(url()).toBe('?tab=board')
  })

  it('selects the default when the selected product disappears', async () => {
    const s = await setup('tab=board&product=tools&version=3')
    s.productIds.value = ['ppg']
    await nextTick()
    expect(s.productId.value).toBe('')
    expect(s.boardCtx.value.prefix).toBe('ppg:staging')
    expect(s.version.value).toBe('')
    expect(url()).toBe('?tab=board')
  })
})

describe('context fallback', () => {
  it('falls back to the selected product staging for an unresolvable ctx/actx', async () => {
    const s = await setup('product=tools&ctx=pr-999&actx=nope')
    expect(s.boardCtx.value.prefix).toBe('tools:staging')
    expect(s.artifactsCtx.value.prefix).toBe('tools:staging')
  })

  it('falls back once PR contexts have loaded without the key', async () => {
    const s = await setup('product=tools&ctx=pr-999', { prLoaded: false })
    s.boardCtx.value = pr(5) // must be replaced by the fallback
    s.prContexts.value = [pr(5)]
    s.prContextsLoaded.value = true
    await nextTick()
    expect(s.boardCtx.value.prefix).toBe('tools:staging')
  })
})

describe('switching product', () => {
  it('keeps the tab, resets both contexts to staging and clears the unit selections', async () => {
    const s = await setup('tab=artifacts&ctx=devel&version=17&actx=releases&aversion=18&tags=container')
    s.qaMajor.value = '17'
    s.productId.value = 'tools'
    await nextTick()
    expect(s.mainTab.value).toBe('artifacts')
    expect(s.boardCtx.value.prefix).toBe('tools:staging')
    expect(s.artifactsCtx.value.prefix).toBe('tools:staging')
    expect(s.version.value).toBe('')
    expect(s.artifactsVersion.value).toBe('')
    expect(s.qaMajor.value).toBe('')
    expect(url()).toBe('?tab=artifacts&tags=container&product=tools')
  })

  it('does not reset anything when the product list reloads unchanged', async () => {
    const s = await setup('tab=board&ctx=devel&version=17')
    s.productIds.value = ['ppg', 'tools', 'extra']
    await nextTick()
    expect(s.boardCtx.value.prefix).toBe('ppg:devel')
    expect(s.version.value).toBe('17')
  })
})

describe('product tags are stripped', () => {
  it('drops product ids from tags on load and from the URL', async () => {
    const s = await setup('tab=board&tags=ppg,container,tools')
    expect(s.activeTags.value).toEqual(['container'])
    expect(url()).toBe('?tab=board&tags=container')
  })

  it('drops the tags param when only product ids were given', async () => {
    const s = await setup('tab=board&tags=ppg')
    expect(s.activeTags.value).toEqual([])
    expect(url()).toBe('?tab=board')
  })

  it('drops a tag that becomes a product id when the list changes', async () => {
    const s = await setup('tab=board&tags=extra,container')
    expect(s.activeTags.value).toEqual(['extra', 'container'])
    s.productIds.value = ['ppg', 'tools', 'extra']
    await nextTick()
    expect(s.activeTags.value).toEqual(['container'])
  })
})

describe('qa tab with non-default product', () => {
  it('lands on the Overview tab', async () => {
    const s = await setup('tab=qa&product=tools')
    expect(s.mainTab.value).toBe('overview')
    expect(s.productId.value).toBe('tools')
    expect(url()).toBe('?product=tools')
  })

  it('keeps the QA tab for the default product', async () => {
    const s = await setup('tab=qa&major=17')
    expect(s.mainTab.value).toBe('qa')
    expect(s.qaMajor.value).toBe('17')
  })

  it('leaves the QA tab when switching to a non-default product', async () => {
    const s = await setup('tab=qa')
    s.productId.value = 'tools'
    await nextTick()
    expect(s.mainTab.value).toBe('overview')
  })
})
