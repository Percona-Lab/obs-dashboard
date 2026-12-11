import { describe, it, expect } from 'vitest'
import { boardContexts, artifactsContexts, prArtifactsContexts } from './contexts'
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
const RELEASES_CONTEXT: Context = { label: 'Releases', apiBase: '/api/releases/ppg', prefix: 'ppg:releases' }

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
        { label: 'Releases', apiBase: '/api/releases/tools', prefix: 'tools:releases' },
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
