import { describe, it, expect } from 'vitest'
import { boardContexts, artifactsContexts, prArtifactsContexts, prBoardContexts } from './contexts'
import type { Context } from '../types/api'
import type { PRGroup, Product } from '../types/api'

const tools: Product = { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['staging', 'releases'] }
const ppg: Product = { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] }

// The contexts the dashboard had when PPG was its only product.
const PPG_DEVEL_CONTEXT: Context = {
  label: 'PPG Devel', apiBase: '/api/products/ppg/devel', prefix: 'ppg:devel', allowedSubprojects: ['containers', 'tarballs'],
}
const PPG_STAGING_CONTEXT: Context = {
  label: 'PPG Staging', apiBase: '/api/products/ppg/staging', prefix: 'ppg:staging', allowedSubprojects: ['containers', 'tarballs'],
}
const RELEASES_CONTEXT: Context = { label: 'Releases', apiBase: '/api/releases/ppg', prefix: 'ppg:releases', anyUnit: true }

const group = (project: string): PRGroup => ({ packages: [{ project }] } as unknown as PRGroup)

describe('board and artifacts contexts', () => {
  it('builds a single staging context for tools', () => {
    expect(boardContexts(tools)).toEqual([{
      label: 'Tools Staging',
      apiBase: '/api/products/tools/staging',
      prefix: 'tools:staging',
      allowedSubprojects: ['containers', 'tarballs'],
    }])
  })
  it('puts devel first when the product has it', () => {
    const labels = boardContexts({ ...tools, tiers: ['devel', 'staging'] }).map(c => c.label)
    expect(labels).toEqual(['Tools Devel', 'Tools Staging'])
  })
  it('always has staging, even with no tiers', () => {
    expect(boardContexts({ ...tools, tiers: [] }).map(c => c.label)).toEqual(['Tools Staging'])
  })
  it('adds Releases after staging regardless of tiers', () => {
    for (const tiers of [['staging'], ['staging', 'releases']] as Product['tiers'][]) {
      expect(artifactsContexts({ ...tools, tiers })).toEqual([
        expect.objectContaining({ label: 'Tools Staging' }),
        { label: 'Releases', apiBase: '/api/releases/tools', prefix: 'tools:releases', anyUnit: true },
      ])
    }
  })
  it('matches the legacy PPG contexts', () => {
    expect(boardContexts(ppg)).toEqual([PPG_DEVEL_CONTEXT, PPG_STAGING_CONTEXT])
    expect(artifactsContexts(ppg)).toEqual([PPG_DEVEL_CONTEXT, PPG_STAGING_CONTEXT, RELEASES_CONTEXT])
  })
})

describe('prArtifactsContexts', () => {
  it('yields a staging context for the product', () => {
    expect(prArtifactsContexts([group('PR:pr-7:tools:staging:percona-release')], 'tools')).toEqual([{
      label: 'PR #7 · Staging',
      apiBase: '/api/pr/pr-7',
      prefix: 'PR:pr-7:tools:staging',
      allowedSubprojects: ['containers', 'tarballs'],
    }])
  })
  it('ignores other products, common and prefix lookalikes', () => {
    expect(prArtifactsContexts([group('PR:pr-7:ppg:staging:18')], 'tools')).toEqual([])
    expect(prArtifactsContexts([group('PR:pr-9:common:deps')], 'tools')).toEqual([])
    expect(prArtifactsContexts([group('PR:pr-7:tools:staging:percona-release')], 'tool')).toEqual([])
  })
  it('keeps the PPG behaviour, sorted by PR descending then staging first', () => {
    const out = prArtifactsContexts([
      group('PR:pr-5:ppg:devel:17'), group('PR:pr-5:ppg:staging:17'), group('PR:pr-12:ppg:staging:18:extras'),
    ], 'ppg')
    expect(out.map(c => c.label)).toEqual(['PR #12 · Staging', 'PR #5 · Staging', 'PR #5 · Devel'])
  })
})

describe('prBoardContexts', () => {
  const ids = ['ppg', 'tool', 'tools']
  const groups = [
    group('PR:pr-7:tools:staging:percona-release'),
    group('PR:pr-9:ppg:staging:17'),
    group('PR:pr-12:common:deps'),
    group('PR:pr-20:tool:staging:x'),
    { packages: [{ project: 'PR:pr-30:ppg:staging:17' }, { project: 'PR:pr-30:tools:staging:y' }, { project: 'PR:pr-30:common' }] } as unknown as PRGroup,
  ]
  const prs = (productId: string) => prBoardContexts(groups, productId, ids).map(c => c.label)

  it('lists a PR under the products it has projects of, newest first', () => {
    expect(prs('ppg')).toEqual(['PR #30', 'PR #12', 'PR #9'])
    expect(prs('tools')).toEqual(['PR #30', 'PR #12', 'PR #7'])
  })
  it('lists a PR with only shared projects under every product', () => {
    for (const id of ids) expect(prs(id)).toContain('PR #12')
  })
  it('compares the product as a whole segment', () => {
    expect(prs('tool')).toEqual(['PR #20', 'PR #12'])
    expect(prs('tools')).not.toContain('PR #20')
  })
  it('lists a PR with unlisted-product and shared projects only under every product', () => {
    const g = [{ packages: [{ project: 'PR:pr-40:ghost:staging:x' }, { project: 'PR:pr-40:common:deps' }] } as unknown as PRGroup]
    for (const id of ids) expect(prBoardContexts(g, id, ids).map(c => c.label)).toEqual(['PR #40'])
  })
  it('lists a PR with a product project and an unlisted one only under that product', () => {
    const g = [{ packages: [{ project: 'PR:pr-41:ghost:staging:x' }, { project: 'PR:pr-41:tools:staging:y' }, { project: 'PR:pr-41:common' }] } as unknown as PRGroup]
    expect(prBoardContexts(g, 'tools', ids)).toHaveLength(1)
    expect(prBoardContexts(g, 'ppg', ids)).toHaveLength(0)
  })
  it('does not list a PR made only of unlisted-product projects', () => {
    const g = [group('PR:pr-42:ghost:staging:x')]
    for (const id of ids) expect(prBoardContexts(g, id, ids)).toEqual([])
  })
  it('keeps the whole-PR context shape', () => {
    expect(prBoardContexts([group('PR:pr-9:ppg:staging:17')], 'ppg', ids)).toEqual([
      { label: 'PR #9', apiBase: '/api/pr/pr-9', prefix: 'PR:pr-9' },
    ])
  })
})
