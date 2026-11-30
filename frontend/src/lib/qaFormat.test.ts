import { describe, it, expect } from 'vitest'
import { fmtDuration, fmtDay, fmtShort, safeHref } from './qaFormat'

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
  it('keeps only http(s) links', () => {
    expect(safeHref('https://x/y')).toBe('https://x/y')
    expect(safeHref('http://x/y')).toBe('http://x/y')
    expect(safeHref('javascript:alert(1)')).toBe('')
    expect(safeHref('')).toBe('')
    expect(safeHref('ftp://x')).toBe('')
  })
})
