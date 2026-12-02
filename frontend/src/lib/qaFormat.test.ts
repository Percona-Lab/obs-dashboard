import { describe, it, expect } from 'vitest'
import {
  fmtDuration, fmtDay, fmtShort, fmtAge, fmtAgo, KIND_TEXT, KIND_MARK, buildNumber, platformNote, weekdayFor,
  runName, scheduleText, projectFamilies, majorRange, sinceText, runLabel,
} from './qaFormat'
import { failure } from '../components/qa/qaFixtures'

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

  it('words run kinds and marks', () => {
    expect(KIND_TEXT.pass).toBe('all passing')
    expect(KIND_TEXT.fail).toBe('new failures')
    expect(KIND_TEXT.known).toBe('known failures only')
    expect(KIND_TEXT.skipped).toBe('skipped, nothing changed')
    expect(KIND_TEXT.error).toBe('failed before any build ran')
    expect(KIND_MARK).toMatchObject({ pass: '✓', fail: '✕', known: 'K', running: '…', queued: '⋯', skipped: '–', error: '!' })
  })
  it('labels a run with its date, kind and manual flag', () => {
    const r = { started_at: '2026-11-28T02:00:00Z', kind: 'fail' as const, manual: false, url: '' }
    expect(runLabel(r)).toBe('Sat 28 Nov: new failures')
    expect(runLabel({ ...r, manual: true })).toBe('Sat 28 Nov: new failures (manual)')
  })
  it('extracts the build number from a Jenkins url', () => {
    expect(buildNumber('https://jenkins.example/job/x/812/')).toBe('812')
    expect(buildNumber('https://jenkins.example/job/x/812')).toBe('812')
    expect(buildNumber('')).toBe('')
  })
  it('words the platform note per state', () => {
    expect(platformNote(failure({ platform_state: 'known', failed_platforms: ['a', 'b'], platform_count: 8 }))).toBe('2 of 8 platforms failed')
    expect(platformNote(failure({ platform_state: 'known', failed_platforms: ['a'], platform_count: 0 }))).toBe('1 platform failed')
    expect(platformNote(failure({ platform_state: 'known', failed_platforms: ['a', 'b'], platform_count: 0 }))).toBe('2 platforms failed')
    expect(platformNote(failure({ platform_state: 'outside' }))).toBe('Failed outside the platform stages (e.g. setup or clean-up)')
    expect(platformNote(failure({ platform_state: 'unknown' }))).toBe('Which platforms failed is not known (no data from Jenkins)')
    expect(platformNote(failure({ platform_state: 'missing' }))).toBe('This build is no longer kept in Jenkins')
  })
  it('finds the weekday of a major in the schedule', () => {
    const s = [{ day: 'mon', major: '14' }, { day: 'sat', major: '19' }]
    expect(weekdayFor(s, '19')).toBe('Saturday')
    expect(weekdayFor(s, '14')).toBe('Monday')
    expect(weekdayFor(s, '99')).toBe('')
  })
  it('names a run', () => {
    expect(runName([], false)).toBe('Nightly')
    expect(runName(['17'], false)).toBe('PG 17 nightly')
    expect(runName(['17', '18'], true)).toBe('PG 17, 18 nightly (re-run)')
    expect(runName([], true)).toBe('Nightly (re-run)')
  })
  it('writes the schedule text', () => {
    expect(scheduleText([])).toBe('')
    expect(scheduleText([{ day: 'mon', major: '14' }])).toBe('Mon PG 14')
    expect(scheduleText([{ day: 'mon', major: '14' }, { day: 'tue', major: '15' }, { day: 'sat', major: '19' }])).toBe('Mon PG 14 → Sat PG 19')
  })
  it('lists the distinct project families', () => {
    expect(projectFamilies([])).toBe('ppg:staging')
    expect(projectFamilies([['ppg:staging:16', 'ppg:devel:16'], ['ppg:staging:17']])).toBe('ppg:devel + ppg:staging')
  })
  it('gives the lowest and highest major', () => {
    expect(majorRange(['16', '9', '19'])).toBe('PG 9 – 19')
    expect(majorRange(['17'])).toBe('PG 17')
    expect(majorRange([])).toBe('')
  })
  it('words the failing-since text', () => {
    expect(sinceText('2026-11-27T02:00:00Z', 2)).toBe('27 Nov · 2 runs')
    expect(sinceText('2026-11-27T02:00:00Z', 1)).toBe('27 Nov · 1 run')
    expect(sinceText(null, 0)).toBe('–')
  })
})
