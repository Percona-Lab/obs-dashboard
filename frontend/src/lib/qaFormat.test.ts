import { describe, it, expect } from 'vitest'
import { fmtDuration, fmtDay, fmtShort, fmtAge, fmtAgo } from './qaFormat'

describe('qaFormat', () => {
  it('formats durations', () => {
    expect(fmtDuration(null)).toBe('–')
    expect(fmtDuration(2700)).toBe('45m')
    expect(fmtDuration(4680)).toBe('1h 18m')
  })
  it('formats days in UTC', () => {
    expect(fmtDay('2026-11-28T02:00:00Z')).toBe('Sat 28 Nov')
    expect(fmtShort('2026-11-28T02:00:00Z')).toBe('28 Nov')
    expect(fmtDay(null)).toBe('–')
    expect(fmtShort(null)).toBe('–')
  })
  it('formats an age against now', () => {
    const now = Date.parse('2026-11-28T03:00:00Z')
    expect(fmtAge('2026-11-28T02:12:00Z', now)).toBe('48m')
    expect(fmtAge(null, now)).toBe('–')
    expect(fmtAgo('2026-11-28T02:57:00Z', now)).toBe('3 min ago')
    expect(fmtAgo('2026-11-28T03:00:00Z', now)).toBe('just now')
  })
})
