// Mirrors backend/internal/qa JSON. Go *T and *time.Time are T | null.

export interface QaKey {
  pipeline: string
  project: string
  component: string
  name: string // the qa entry's name: tells sibling entries of one pipeline apart
  label: string
  old_major: string
}

export interface QaJob {
  name: string
  status: string
  conclusion: string
  url: string
  jenkins_url: string
}

export interface QaScheduleDay {
  day: string
  major: string
}

export type QaRunKind = 'pass' | 'known' | 'fail' | 'running' | 'queued' | 'skipped' | 'error'

export interface QaRunDot {
  started_at: string
  kind: QaRunKind
  manual: boolean
  url: string
}

export interface QaActiveRun {
  majors: string[]
  url: string
  queued: boolean
  rerun: boolean
  since: string
  done: number
  total: number
  failing: number
  jobs: QaJob[]
}

export type QaMajorStatus = 'pass' | 'known' | 'fail' | 'running' | 'queued' | 'none'

export interface QaMajorRow {
  major: string
  status: QaMajorStatus
  failing: number
  new: number
  total: number
  not_run: number
  jobs_done: number
  jobs_total: number
  last_run_at: string | null
  last_run_url: string
  latest_night: QaRunDot | null
  runtime_s: number | null
  median_s: number | null
  slow: boolean
  slow_pct: number
  runs: QaRunDot[]
}

export type QaPlatformState = 'known' | 'unknown' | 'outside' | 'missing'

export interface QaFailure {
  major: string
  key: QaKey
  title: string
  build_title: string
  project: string
  new: boolean
  markable: boolean // false: its report predates qa entry names, so its key is not final
  mark_id: number
  ticket: string
  ticket_url: string
  all_majors: boolean
  failed_platforms: string[]
  platform_count: number
  platform_state: QaPlatformState
  since: string | null
  since_runs: number
  build_url: string
}

export interface QaNotRunBuild {
  label: string
  pipeline: string
  error: string
  job_url: string
}

export interface QaSlowBuild {
  name: string
  duration_s: number
  usual_s: number | null
}

export interface QaRuntime {
  started_at: string
  manual: boolean
  seconds: number
  slow: boolean
}

export interface QaMajorDetail {
  major: string
  last_run_at: string | null
  last_run_end_at: string | null
  last_run_manual: boolean
  failing: number
  new: number
  known_tickets: string[]
  total: number
  not_run: QaNotRunBuild[]
  runtime_s: number | null
  median_s: number | null
  slow: boolean
  slow_pct: number
  slowest: QaSlowBuild | null
  runtimes: QaRuntime[]
  failing_builds: QaFailure[]
  projects: string[]
}

export interface QaPassingMark {
  mark_id: number
  ticket: string
  ticket_url: string
  title: string
  build_title: string
  all_majors: boolean
  passing_runs: number
}

export interface QaDashboard {
  enabled: boolean
  generated_at: string
  refreshed_at: string | null
  schedule: QaScheduleDay[]
  warnings: string[]
  active: QaActiveRun[]
  majors: QaMajorRow[]
  failures: QaFailure[]
  details: Record<string, QaMajorDetail>
  passing_marks: QaPassingMark[]
  unseen_marks: QaPassingMark[] // match no build of the latest runs; passing_runs is 0
}

export interface QaMarkRequest {
  key: QaKey
  major: string
  all_majors: boolean
  ticket: string
  title: string
}
