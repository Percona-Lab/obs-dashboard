import type { Context, PRGroup, Product } from '../types/api'
import { prProjectProduct } from './project'

// Subprojects absorbed into the plain version entry; every other subproject
// (extras, tde, …) surfaces as a <version>:<sub> entry in the version selector.
const ABSORBED_SUBPROJECTS = ['containers', 'tarballs']

function tierContext(p: Product, tier: 'devel' | 'staging'): Context {
  const name = tier.charAt(0).toUpperCase() + tier.slice(1)
  return {
    label: `${p.label} ${name}`,
    apiBase: `/api/products/${p.id}/${tier}`,
    prefix: `${p.id}:${tier}`,
    allowedSubprojects: [...ABSORBED_SUBPROJECTS],
  }
}

export function stagingContext(p: Product): Context {
  return tierContext(p, 'staging')
}

// boardContexts: devel (when the product has it) then staging. Staging is
// always present.
export function boardContexts(p: Product): Context[] {
  const out: Context[] = []
  if (p.tiers.includes('devel')) out.push(tierContext(p, 'devel'))
  out.push(stagingContext(p))
  return out
}

// artifactsContexts: the board contexts plus Releases, which is always listed.
export function artifactsContexts(p: Product): Context[] {
  return [
    ...boardContexts(p),
    { label: 'Releases', apiBase: `/api/releases/${p.id}`, prefix: `${p.id}:releases`, anyUnit: true },
  ]
}

// prBoardContexts: one board context per PR, newest first. A PR is listed
// under the products it has projects of; a PR with no project of any product
// (only shared trees such as PR:<pr>:common) is listed under every product.
export function prBoardContexts(groups: PRGroup[], productId: string, productIds: string[]): Context[] {
  const owners = new Map<string, Set<string>>() // PR segment → products it touches
  for (const group of groups) {
    for (const pkg of group.packages) {
      const parts = pkg.project.split(':')
      const prIdx = parts.findIndex(p => p.toLowerCase() === 'pr')
      if (prIdx < 0 || prIdx + 1 >= parts.length) continue
      const prSegment = parts[prIdx + 1] // "pr-92"
      if (!owners.has(prSegment)) owners.set(prSegment, new Set())
      const owner = prProjectProduct(pkg.project, productIds)
      if (owner !== undefined) owners.get(prSegment)!.add(owner)
    }
  }
  const prNumber = (segment: string) => parseInt(segment.replace(/^pr-/i, ''))
  return [...owners]
    .filter(([, products]) => products.size === 0 || products.has(productId))
    .map(([prSegment]) => prSegment)
    .sort((a, b) => (prNumber(b) || 0) - (prNumber(a) || 0))
    .map(prSegment => ({
      label: `PR #${prSegment.replace(/^pr-/i, '')}`,
      apiBase: `/api/pr/${prSegment}`,
      prefix: `PR:${prSegment}`,
    }))
}

const PR_TIERS = ['staging', 'devel'] as const

// prArtifactsContexts expands PR package groups into one Artifacts context per
// (PR, tier). PR projects follow the devel/staging-restructured layout
// PR:<pr>:<product>:<tier>:<unit>[:<sub>], so each tier needs its own
// context whose prefix includes <product>:<tier> — that way the shared
// deriveVersionKeys/matchesVersionKey (which read the version at the prefix
// depth) resolve the unit, exactly as they do for the devel/staging
// contexts, and 'containers' folds into the plain version entry. PR projects
// without a unit under <product>:<tier> (e.g. common:deps) contribute no context.
export function prArtifactsContexts(groups: PRGroup[], productId: string): Context[] {
  const seen = new Set<string>()
  const contexts: Context[] = []
  for (const group of groups) {
    for (const pkg of group.packages) {
      const parts = pkg.project.split(':')
      const prIdx = parts.findIndex(p => p.toLowerCase() === 'pr')
      // Expect: …:PR:<pr>:<product>:<tier>:<unit>…
      if (prIdx < 0) continue
      const prSegment = parts[prIdx + 1]
      const tier = parts[prIdx + 3]
      const version = parts[prIdx + 4]
      if (!prSegment || parts[prIdx + 2] !== productId) continue
      if (!PR_TIERS.includes(tier as (typeof PR_TIERS)[number])) continue
      if (!version) continue
      const key = `${prSegment}:${tier}`
      if (seen.has(key)) continue
      seen.add(key)
      const prNum = prSegment.replace(/^pr-/i, '')
      const tierLabel = tier.charAt(0).toUpperCase() + tier.slice(1)
      contexts.push({
        label: `PR #${prNum} · ${tierLabel}`,
        apiBase: `/api/pr/${prSegment}`,
        prefix: `PR:${prSegment}:${productId}:${tier}`,
        allowedSubprojects: ['containers', 'tarballs'],
      })
    }
  }
  contexts.sort((a, b) => {
    const na = parseInt(a.prefix.split(':')[1]?.replace(/^pr-/i, '') ?? '0')
    const nb = parseInt(b.prefix.split(':')[1]?.replace(/^pr-/i, '') ?? '0')
    if (na !== nb) return nb - na // PR number descending
    const ta = a.prefix.split(':')[3] ?? ''
    const tb = b.prefix.split(':')[3] ?? ''
    if (ta === tb) return 0
    return ta === 'staging' ? -1 : 1 // staging before devel
  })
  return contexts
}
