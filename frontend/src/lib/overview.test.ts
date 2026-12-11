import { describe, it, expect } from 'vitest'
import { groupOverviewProjects } from './overview'
import type { Product } from '../types/api'

const products: Product[] = [
  { id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'] },
  { id: 'tool', label: 'Tool', unit_label: 'Tool', tiers: ['devel'] },
  { id: 'tools', label: 'Tools', unit_label: 'Tool', tiers: ['devel'] },
]
const rows = (...p: string[]) => p.map(project => ({ project }))

describe('groupOverviewProjects', () => {
  it('groups by product in list order, then Shared and PRs', () => {
    const out = groupOverviewProjects(rows(
      'common', 'tools:staging:1', 'PR:pr-9:ppg:staging:17', 'ppg:releases:17', 'ppg:common', 'tool:devel:x',
    ), products)
    expect(out.map(s => [s.key, s.title, s.rows.map(r => r.project)])).toEqual([
      ['ppg', 'PPG', ['ppg:releases:17', 'ppg:common']],
      ['tool', 'Tool', ['tool:devel:x']],
      ['tools', 'Tools', ['tools:staging:1']],
      ['shared', 'Shared and PRs', ['common', 'PR:pr-9:ppg:staging:17']],
    ])
  })

  it('does not match a product by raw string prefix', () => {
    const out = groupOverviewProjects(rows('tools:staging:1'), [products[1]])
    expect(out).toEqual([])
  })

  it('omits empty sections', () => {
    const out = groupOverviewProjects(rows('ppg:devel:17'), products)
    expect(out.map(s => s.key)).toEqual(['ppg'])
  })
})
