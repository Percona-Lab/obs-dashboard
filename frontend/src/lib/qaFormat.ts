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

// The URL when it is absolute http(s), else '' (never a javascript: href).
export function safeHref(url: string): string {
  return /^https?:\/\//i.test(url) ? url : ''
}
