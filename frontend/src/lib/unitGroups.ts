import type { UnitRow } from '../types/release'

export interface UnitGroup { key: string; title: string; rows: UnitRow[] }

// Unit roots look like <product>:staging:<unit>[:extras]; the third segment names the unit.
function unitName(unit: string): string {
  return unit.split(':')[2] ?? 'common'
}

const numeric = (k: string) => /^\d+$/.test(k)

// Groups units by their unit segment, titled "<unitLabel> <unit>". Numeric
// units come first, newest first; names follow alphabetically; "Common" last.
export function groupUnits(units: UnitRow[], unitLabel: string): UnitGroup[] {
  const m = new Map<string, UnitRow[]>()
  for (const u of units) {
    const k = unitName(u.unit)
    m.set(k, [...(m.get(k) ?? []), u])
  }
  const keys = [...m.keys()].sort((a, b) => {
    if (a === 'common') return 1
    if (b === 'common') return -1
    if (numeric(a) && numeric(b)) return parseInt(b, 10) - parseInt(a, 10)
    if (numeric(a)) return -1
    if (numeric(b)) return 1
    return a.localeCompare(b)
  })
  return keys.map((k) => ({ key: k, title: k === 'common' ? 'Common' : `${unitLabel} ${k}`, rows: m.get(k)! }))
}
