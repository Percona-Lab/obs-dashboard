import { watch, watchEffect, onMounted, ref, type Ref } from 'vue'
import type { Context } from '../types/api'
import type { WindowKey } from '../types/overview'
import type { CveView } from '../types/cveReport'

export type MainTab = 'board' | 'artifacts' | 'overview' | 'release' | 'settings' | 'cves' | 'qa'

export function contextToKey(ctx: Context): string {
  const parts = ctx.prefix.split(':')
  const prIdx = parts.findIndex(p => p.toLowerCase() === 'pr')
  if (prIdx >= 0) {
    return parts[prIdx + 1] // e.g. "pr-106"
  }
  return parts[parts.length - 1] // "devel" | "staging" | "releases"
}

export function keyToContext(key: string, contexts: Context[]): Context | undefined {
  return contexts.find(c => contextToKey(c) === key)
}

interface UrlStateOptions {
  mainTab: Ref<MainTab>
  boardCtx: Ref<Context>
  version: Ref<string>
  activeTags: Ref<string[]>
  artifactsCtx: Ref<Context>
  artifactsVersion: Ref<string>
  artifactsTab: Ref<'packages' | 'containers' | 'tarballs'>
  // Context lists of the selected product; they must follow productId.
  boardContexts: Ref<Context[]>
  artifactsContexts: Ref<Context[]>
  overviewWindow: Ref<WindowKey>
  activeInstances: Ref<string[]>
  cveView: Ref<CveView>
  qaMajor: Ref<string>
  // Selected product id; '' or an id not in productIds means the default.
  productId: Ref<string>
  // Known product ids, default first. Empty until the list has loaded: the
  // URL is read only once it is known, since contexts depend on the product.
  productIds: Ref<string[]>
  // True once the PR contexts are in the context lists; until then a ctx/actx
  // key that does not resolve is kept pending rather than dropped.
  prContextsLoaded: Ref<boolean>
}

export function useUrlState(state: UrlStateOptions): void {
  const {
    mainTab, boardCtx, version, activeTags,
    artifactsCtx, artifactsVersion, artifactsTab,
    boardContexts, artifactsContexts, overviewWindow,
    activeInstances, cveView, qaMajor,
    productId, productIds, prContextsLoaded,
  } = state

  // Raw URL keys awaiting the PR contexts, which load async.
  let pendingBoardKey: string | null = null
  let pendingArtifactsKey: string | null = null
  // Product the contexts and unit selections currently belong to.
  let currentProduct = ''
  // Reactive so watchEffect re-runs once the URL has been read
  const hydrated = ref(false)

  function effectiveProduct(): string {
    return productIds.value.includes(productId.value) ? productId.value : (productIds.value[0] ?? '')
  }

  function isDefaultProduct(): boolean {
    return effectiveProduct() === productIds.value[0]
  }

  // The switcher already scopes by product, so a product id is not a tag filter.
  function stripProductTags(): void {
    if (activeTags.value.some(t => productIds.value.includes(t))) {
      activeTags.value = activeTags.value.filter(t => !productIds.value.includes(t))
    }
  }

  // Staging of the selected product: the fallback for every unresolvable context.
  function toStaging(ctx: Ref<Context>, contexts: Context[]): void {
    const staging = keyToContext('staging', contexts)
    if (staging && staging.prefix !== ctx.value.prefix) ctx.value = staging
  }

  // Applies a URL context key. Returns the key while it has to wait for the
  // PR contexts; once they are loaded an unresolvable key falls back to Staging.
  function resolveContext(key: string | null, ctx: Ref<Context>, contexts: Context[]): string | null {
    if (!key) return null
    const resolved = keyToContext(key, contexts)
    if (resolved) {
      ctx.value = resolved
      return null
    }
    if (!prContextsLoaded.value) return key
    toStaging(ctx, contexts)
    return null
  }

  function hydrate(): void {
    const params = new URLSearchParams(window.location.search)

    // Product first: the contexts below are those of the selected product.
    const product = params.get('product')
    productId.value = product && productIds.value.includes(product) ? product : ''
    currentProduct = effectiveProduct()

    const tab = params.get('tab')
    if (tab === 'board' || tab === 'artifacts' || tab === 'overview' || tab === 'release' || tab === 'settings' || tab === 'cves' || tab === 'qa') mainTab.value = tab
    // QA exists only for the default product.
    if (mainTab.value === 'qa' && !isDefaultProduct()) mainTab.value = 'overview'

    const ver = params.get('version')
    if (ver) version.value = ver

    const tags = params.get('tags')
    if (tags) activeTags.value = tags.split(',').filter(Boolean)
    stripProductTags()

    const instancesParam = params.get('instances')
    if (instancesParam) activeInstances.value = instancesParam.split(',').filter(Boolean)

    const aver = params.get('aversion')
    if (aver) artifactsVersion.value = aver

    const sub = params.get('sub')
    if (sub === 'packages' || sub === 'containers' || sub === 'tarballs') artifactsTab.value = sub

    const owin = params.get('owin')
    if (owin === '24h' || owin === '48h' || owin === '7d') overviewWindow.value = owin

    const cview = params.get('cview')
    if (cview === 'released' || cview === 'images') cveView.value = cview

    const major = params.get('major')
    if (major) qaMajor.value = major

    // Start from the selected product's Staging, then apply the URL keys.
    toStaging(boardCtx, boardContexts.value)
    toStaging(artifactsCtx, artifactsContexts.value)
    pendingBoardKey = resolveContext(params.get('ctx'), boardCtx, boardContexts.value)
    pendingArtifactsKey = resolveContext(params.get('actx'), artifactsCtx, artifactsContexts.value)

    hydrated.value = true
  }

  // Read the URL once, on mount or as soon as the product list is known.
  onMounted(() => {
    if (productIds.value.length > 0) {
      hydrate()
      return
    }
    const stop = watch(() => productIds.value.length > 0, (known) => {
      if (!known) return
      stop()
      hydrate()
    })
  })

  // Resolve a pending board ctx once the PR contexts load
  watch([boardContexts, prContextsLoaded], () => {
    if (!pendingBoardKey) return
    pendingBoardKey = resolveContext(pendingBoardKey, boardCtx, boardContexts.value)
  })

  // Resolve a pending artifacts ctx once the PR contexts load
  watch([artifactsContexts, prContextsLoaded], () => {
    if (!pendingArtifactsKey) return
    pendingArtifactsKey = resolveContext(pendingArtifactsKey, artifactsCtx, artifactsContexts.value)
  })

  // Product changes after the URL was read: the switcher, or a reloaded list
  // that no longer has the selected product. The tab is kept; what belonged
  // to the old product is reset.
  watch([productId, productIds], () => {
    if (!hydrated.value || productIds.value.length === 0) return
    if (productId.value && !productIds.value.includes(productId.value)) productId.value = ''
    stripProductTags()
    const product = effectiveProduct()
    if (product === currentProduct) return
    currentProduct = product
    pendingBoardKey = null
    pendingArtifactsKey = null
    version.value = ''
    artifactsVersion.value = ''
    qaMajor.value = ''
    toStaging(boardCtx, boardContexts.value)
    toStaging(artifactsCtx, artifactsContexts.value)
    if (mainTab.value === 'qa' && !isDefaultProduct()) mainTab.value = 'overview'
  })

  // Write URL whenever any state ref changes; omit default-value params
  watchEffect(() => {
    if (!hydrated.value) return
    const params = new URLSearchParams()

    if (mainTab.value !== 'overview') params.set('tab', mainTab.value) // overview is the default tab

    const boardKey = contextToKey(boardCtx.value)
    if (boardKey !== 'staging') params.set('ctx', boardKey)

    if (version.value) params.set('version', version.value)

    if (activeTags.value.length > 0) params.set('tags', activeTags.value.join(','))

    if (activeInstances.value.length > 0) params.set('instances', activeInstances.value.join(','))

    const artKey = contextToKey(artifactsCtx.value)
    if (artKey !== 'staging') params.set('actx', artKey)

    if (artifactsVersion.value) params.set('aversion', artifactsVersion.value)

    if (artifactsTab.value !== 'packages') params.set('sub', artifactsTab.value)

    if (overviewWindow.value !== '24h') params.set('owin', overviewWindow.value)

    if (cveView.value !== 'staging') params.set('cview', cveView.value)

    if (mainTab.value === 'qa' && qaMajor.value) params.set('major', qaMajor.value)

    // The default product is implied by a URL without the param.
    const product = effectiveProduct()
    if (product && product !== productIds.value[0]) params.set('product', product)

    const search = params.toString()
    history.replaceState(null, '', search ? `?${search}` : window.location.pathname)
  })
}
