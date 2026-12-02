import type { QaFailure, QaRunDot, QaRunKind, QaScheduleDay } from '../types/qa'

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

// '45m', '1h 18m'; '–' when unknown.
export function fmtDuration(seconds: number | null): string {
  if (seconds === null) return '–'
  const mins = Math.round(seconds / 60)
  if (mins < 60) return `${mins}m`
  return `${Math.floor(mins / 60)}h ${mins % 60}m`
}

function parse(iso: string | null): Date | null {
  if (!iso) return null
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? null : d
}

// 'Sat 28 Nov' (UTC).
export function fmtDay(iso: string | null): string {
  const d = parse(iso)
  if (!d) return '–'
  return `${DAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`
}

// '28 Nov' (UTC).
export function fmtShort(iso: string | null): string {
  const d = parse(iso)
  if (!d) return '–'
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`
}

// Pill classes per major status and dot classes per run kind (theme colours only).
export const STATUS_PILL: Record<string, string> = {
  pass: 'bg-ok-tint text-ok',
  known: 'bg-warn-tint text-warn',
  fail: 'bg-fail-tint text-fail',
  running: 'bg-info-tint text-info',
  queued: 'bg-info-tint text-info',
  none: 'bg-blocked-tint text-blocked',
}

export const KIND_DOT: Record<string, string> = {
  pass: 'bg-ok',
  known: 'bg-warn',
  fail: 'bg-fail',
  error: 'bg-fail',
  running: 'bg-info',
  queued: 'bg-info',
  skipped: 'bg-text-muted',
}

// 'just now', '3 min ago', '2h 5m ago' for an ISO time against now (ms).
export function fmtAgo(iso: string | null, now: number): string {
  const d = parse(iso)
  if (!d) return '–'
  const mins = Math.max(0, Math.round((now - d.getTime()) / 60_000))
  if (mins < 1) return 'just now'
  return mins < 60 ? `${mins} min ago` : `${fmtDuration(mins * 60)} ago`
}

// How long ago an ISO time was, as a duration ('48m'), against now (ms).
export function fmtAge(iso: string | null, now: number): string {
  const d = parse(iso)
  if (!d) return '–'
  return fmtDuration(Math.max(0, (now - d.getTime()) / 1000))
}

export const KIND_TEXT: Record<QaRunKind, string> = {
  pass: 'all passing',
  fail: 'new failures',
  known: 'known failures only',
  running: 'running',
  queued: 'queued',
  skipped: 'skipped, nothing changed',
  error: 'failed before any build ran',
}

export const KIND_MARK: Record<QaRunKind, string> = {
  pass: '✓',
  fail: '✕',
  known: 'K',
  running: '…',
  queued: '⋯',
  skipped: '–',
  error: '!',
}

// Literal classes (Tailwind must see them whole) for a run square and its legend swatch.
export const KIND_SQUARE: Record<QaRunKind, string> = {
  pass: 'bg-ok-tint text-ok border-ok',
  known: 'bg-warn-tint text-warn border-warn',
  fail: 'bg-fail-tint text-fail border-fail',
  error: 'bg-fail-tint text-fail border-fail',
  running: 'bg-info-tint text-info border-info border-dashed',
  queued: 'bg-bg-card-2 text-text-muted border-text-muted border-dashed',
  skipped: 'bg-bg-card-2 text-text-muted border-border',
}

// 'Sat 28 Nov: new failures', plus ' (manual)' for a manual run.
export function runLabel(r: QaRunDot): string {
  return `${fmtDay(r.started_at)}: ${KIND_TEXT[r.kind]}${r.manual ? ' (manual)' : ''}`
}

// '812' from 'https://jenkins.example/job/x/812/' (the last path segment); '' when there is none.
export function buildNumber(url: string): string {
  try {
    const parts = new URL(url).pathname.split('/').filter((p) => p !== '')
    return parts[parts.length - 1] ?? ''
  } catch {
    return ''
  }
}

export function platformNote(f: QaFailure): string {
  switch (f.platform_state) {
    case 'known': {
      const n = f.failed_platforms.length
      return f.platform_count > 0 ? `${n} of ${f.platform_count} platforms failed` : `${n} ${n === 1 ? 'platform' : 'platforms'} failed`
    }
    case 'outside': return 'Failed outside the platform stages (e.g. setup or clean-up)'
    case 'missing': return 'This build is no longer kept in Jenkins'
    default: return 'Which platforms failed is not known (no data from Jenkins)'
  }
}

const WEEKDAYS: Record<string, string> = { mon: 'Monday', tue: 'Tuesday', wed: 'Wednesday', thu: 'Thursday', fri: 'Friday', sat: 'Saturday', sun: 'Sunday' }

// 'Saturday' for the day a major runs, '' when it is not scheduled.
export function weekdayFor(schedule: QaScheduleDay[], major: string): string {
  const d = schedule.find((s) => s.major === major)
  return d ? (WEEKDAYS[d.day.slice(0, 3).toLowerCase()] ?? d.day) : ''
}

// 'PG 17 nightly', 'PG 17, 18 nightly (re-run)', or 'Nightly' before any build names a major.
export function runName(majors: string[], rerun: boolean): string {
  return `${majors.length ? `PG ${majors.join(', ')} nightly` : 'Nightly'}${rerun ? ' (re-run)' : ''}`
}

// 'Mon PG 14 → Sat PG 19'.
export function scheduleText(schedule: QaScheduleDay[]): string {
  if (schedule.length === 0) return ''
  const label = (d: QaScheduleDay) => `${d.day[0].toUpperCase()}${d.day.slice(1)} PG ${d.major}`
  return schedule.length === 1 ? label(schedule[0]) : `${label(schedule[0])} → ${label(schedule[schedule.length - 1])}`
}

// Distinct first-two-segment families of OBS projects ('ppg:staging'), joined by ' + '.
export function projectFamilies(projectLists: string[][]): string {
  const set = new Set<string>()
  for (const list of projectLists) for (const p of list) set.add(p.split(':').slice(0, 2).join(':'))
  return set.size === 0 ? 'ppg:staging' : [...set].sort().join(' + ')
}

// 'PG 14 – 19' from the lowest and highest major, 'PG 17' for one, '' for none.
export function majorRange(majors: string[]): string {
  const nums = majors.map(Number).filter((n) => Number.isFinite(n)).sort((a, b) => a - b)
  if (nums.length === 0) return ''
  const lo = nums[0]
  const hi = nums[nums.length - 1]
  return lo === hi ? `PG ${lo}` : `PG ${lo} – ${hi}`
}

// '27 Nov · 2 runs'; '–' when the failure has no start.
export function sinceText(since: string | null, runs: number): string {
  if (since === null) return '–'
  return `${fmtShort(since)} · ${runs} ${runs === 1 ? 'run' : 'runs'}`
}
