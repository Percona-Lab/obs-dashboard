import type { QaActiveRun, QaDashboard, QaFailure, QaMajorDetail, QaMajorRow } from '../../types/qa'

export const failure = (o: Partial<QaFailure> = {}): QaFailure => ({
  major: '16',
  key: { pipeline: 'ppg-qa', project: 'ppg:staging:16', component: 'pg_repack', name: '', label: 'rocky-9', old_major: '' },
  title: 'pg_repack-parallel · rocky-9',
  build_title: 'pg_repack-parallel · rocky-9',
  project: 'ppg:staging:16',
  new: true,
  mark_id: 0,
  ticket: '',
  ticket_url: '',
  all_majors: false,
  failed_platforms: ['rocky-9', 'debian-12'],
  platform_count: 8,
  platform_state: 'known',
  since: '2026-11-27T02:00:00Z',
  since_runs: 2,
  build_url: 'https://jenkins.example/job/x/812/',
  ...o,
})

export const row = (o: Partial<QaMajorRow> = {}): QaMajorRow => ({
  major: '17',
  status: 'pass',
  failing: 0,
  new: 0,
  total: 50,
  not_run: 0,
  jobs_done: 0,
  jobs_total: 0,
  last_run_at: '2026-11-26T02:00:00Z',
  last_run_url: 'https://github.com/o/r/actions/runs/1',
  latest_night: null,
  runtime_s: 7500,
  median_s: 7000,
  slow: false,
  slow_pct: 0,
  runs: [
    { started_at: '2026-11-26T02:00:00Z', kind: 'pass', manual: false, url: 'https://github.com/o/r/actions/runs/1' },
    { started_at: '2026-11-25T02:00:00Z', kind: 'fail', manual: false, url: 'https://github.com/o/r/actions/runs/2' },
  ],
  ...o,
})

export const activeRun = (o: Partial<QaActiveRun> = {}): QaActiveRun => ({
  majors: ['18'],
  url: 'https://github.com/o/r/actions/runs/9',
  queued: false,
  rerun: false,
  since: new Date(Date.now() - 48 * 60_000).toISOString(),
  done: 31,
  total: 52,
  failing: 2,
  jobs: [
    { name: 'OBS QA / pg18-a', status: 'completed', conclusion: 'success', url: 'https://github.com/o/r/jobs/1', jenkins_url: 'https://jenkins.example/job/a/1/' },
    { name: 'OBS QA / pg18-b', status: 'in_progress', conclusion: '', url: 'https://github.com/o/r/jobs/2', jenkins_url: '' },
  ],
  ...o,
})

export const detail = (o: Partial<QaMajorDetail> = {}): QaMajorDetail => ({
  major: '16',
  last_run_at: '2026-11-28T02:00:00Z',
  last_run_end_at: '2026-11-28T03:18:00Z',
  last_run_manual: false,
  failing: 1,
  new: 1,
  known_tickets: [],
  total: 50,
  not_run: [{ label: 'tde-rocky', pipeline: 'ppg-tde', error: 'Jenkins timeout', job_url: 'https://github.com/o/r/jobs/7' }],
  runtime_s: 7800,
  median_s: 5100,
  slow: true,
  slow_pct: 52,
  slowest: { name: 'pg_tde-long', duration_s: 3600, usual_s: 1800 },
  runtimes: [
    { started_at: '2026-11-28T02:00:00Z', manual: false, seconds: 7800, slow: true },
    { started_at: '2026-11-27T02:00:00Z', manual: false, seconds: 5100, slow: false },
  ],
  failing_builds: [failure()],
  projects: ['ppg:staging:16'],
  ...o,
})

export const dashboard = (o: Partial<QaDashboard> = {}): QaDashboard => ({
  enabled: true,
  generated_at: new Date().toISOString(),
  refreshed_at: new Date(Date.now() - 3 * 60_000).toISOString(),
  schedule: [{ day: 'mon', major: '14' }, { day: 'sat', major: '19' }],
  warnings: [],
  active: [],
  majors: [row({ major: '16', status: 'fail', failing: 1, new: 1 }), row()],
  failures: [failure()],
  details: { '16': detail() },
  passing_marks: [],
  ...o,
})
