import { describe, it, expect } from 'vitest'
import { groupUnits } from './unitGroups'
import type { UnitRow } from '../types/release'

const row = (unit: string): UnitRow => ({
  unit, members: [], release_project: '', release_dir: '', last_release: '', built: 1, total: 1, tickable: true,
})

describe('groupUnits', () => {
  it('titles tool units by name, alphabetically', () => {
    const g = groupUnits([row('tools:staging:telemetry-agent'), row('tools:staging:percona-release')], 'Tool')
    expect(g.map(x => x.title)).toEqual(['Tool percona-release', 'Tool telemetry-agent'])
  })
  it('sorts numeric units descending, then names, with Common last', () => {
    const g = groupUnits([
      row('ppg:staging:17'), row('ppg:staging:18'), row('ppg:staging:9'), row('ppg:staging:alpha'), row('ppg:staging:common:tools'), row('ppg:staging'),
    ], 'PostgreSQL')
    expect(g.map(x => x.title)).toEqual(['PostgreSQL 18', 'PostgreSQL 17', 'PostgreSQL 9', 'PostgreSQL alpha', 'Common'])
    expect(g[4].rows.map(r => r.unit)).toEqual(['ppg:staging:common:tools', 'ppg:staging'])
  })
})
