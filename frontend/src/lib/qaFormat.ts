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
