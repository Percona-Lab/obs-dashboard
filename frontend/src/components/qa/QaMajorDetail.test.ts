// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaMajorDetail from './QaMajorDetail.vue'
import { detail, row, failure } from './qaFixtures'

const mountDetail = (d = detail(), signedIn = true) => mount(QaMajorDetail, { props: { detail: d, row: row({ major: '16', status: 'fail' }), signedIn, schedule: [{ day: 'mon', major: '14' }, { day: 'sat', major: '16' }], refreshedAt: new Date(Date.now() - 3 * 60_000).toISOString() } })

describe('QaMajorDetail', () => {
  it('has the back control and the header with projects, weekday and update time', () => {
    const w = mountDetail()
    expect(w.get('[data-testid="back"]').text()).toBe('← All majors')
    expect(w.get('[data-testid="qa-title"]').text()).toBe('PG 16')
    expect(w.get('[data-testid="qa-subtitle"]').text()).toBe('ppg:staging:16 · nightly on Saturday')
    expect(w.get('[data-testid="qa-updated"]').text()).toBe('updated 3 min ago')
    expect(w.text()).toContain('Refreshes every 10 min')
    expect(mount(QaMajorDetail, { props: { detail: detail({ projects: ['a:b:16', 'c:d:16'] }), row: row(), signedIn: false, schedule: [] } }).get('[data-testid="qa-subtitle"]').text()).toBe('a:b:16 + c:d:16')
  })

  it('shows the four summary cards', () => {
    const w = mountDetail(detail({ known_tickets: ['PG-1'], failing: 3, new: 1 }))
    const failing = w.get('[data-testid="card-failing"]')
    expect(failing.text()).toContain('Failing (last run)')
    expect(failing.get('[data-testid="failing-value"]').text()).toBe('3 / 50')
    expect(failing.get('[data-testid="failing-value"]').classes()).toContain('text-fail')
    expect(failing.text()).toContain('1 new · 2 known (PG-1) · 1 not run')
    const last = w.get('[data-testid="card-last-run"]')
    expect(last.text()).toContain('Sat 28 Nov')
    expect(last.text()).toContain('02:00 → 03:18 UTC · nightly')
    expect(last.get('a').attributes('href')).toBe('https://github.com/o/r/actions/runs/1')
    const rt = w.get('[data-testid="card-runtime"]')
    expect(rt.text()).toContain('2h 10m')
    expect(rt.text()).toContain('+52% vs median 1h 25m')
    const slowest = w.get('[data-testid="card-slowest"]')
    expect(slowest.text()).toContain('Slowest build')
    expect(slowest.text()).toContain('pg_tde-long')
    expect(slowest.text()).toContain('1h 0m · usually 30m')
  })

  it('summary variants: zero failing is ok-coloured, manual run, median only, no slowest', () => {
    const w = mountDetail(detail({ failing: 0, new: 0, not_run: [], last_run_manual: true, slow: false, slowest: null }))
    expect(w.get('[data-testid="failing-value"]').classes()).toContain('text-ok')
    expect(w.get('[data-testid="card-failing"]').text()).toContain('0 new')
    expect(w.get('[data-testid="card-failing"]').text()).not.toContain('not run')
    expect(w.get('[data-testid="card-last-run"]').text()).toContain('· manual')
    expect(w.get('[data-testid="card-runtime"]').text()).toContain('median 1h 25m')
    expect(w.get('[data-testid="card-runtime"]').text()).not.toContain('vs median')
    expect(w.get('[data-testid="card-slowest"]').text()).toContain('Not available (Jenkins)')
  })

  it('draws the run time chart with its heading and note', () => {
    const w = mountDetail()
    expect(w.text()).toContain('Run time, last 5 runs')
    expect(w.text()).toContain("From the run's start to its last build finishing · dashed line: median")
    expect(w.findAll('[data-testid="runtime-col"]')).toHaveLength(2)
    expect(w.find('[data-testid="median-line"]').exists()).toBe(true)
  })

  it('shows the empty state for failing builds', () => {
    const w = mountDetail(detail({ failing_builds: [] }))
    expect(w.text()).toContain('Failing builds, by platform')
    expect(w.get('[data-testid="no-failing"]').text()).toBe('Nothing failing in the last run.')
  })

  it('lists builds that did not run with error and job link, with a fallback text', () => {
    const w = mountDetail(detail({ not_run: [
      { label: 'tde-rocky', pipeline: 'ppg-tde', error: 'Jenkins timeout', job_url: 'https://github.com/o/r/jobs/7' },
      { label: 'plain', pipeline: 'ppg', error: '', job_url: 'javascript:alert(1)' },
    ] }))
    const rows = w.findAll('[data-testid="not-run-row"]')
    expect(w.text()).toContain('Not run (2)')
    expect(w.text()).toContain("Builds of the last run that Jenkins never ran. Their GitHub jobs passed, so GitHub doesn't show them as failing.")
    expect(rows[0].text()).toContain('ppg-tde · tde-rocky')
    expect(rows[0].text()).toContain('GitHub job ↗')
    expect(rows[0].text()).toContain('Jenkins timeout')
    expect(rows[0].get('a').attributes('href')).toBe('https://github.com/o/r/jobs/7')
    expect(rows[1].text()).toContain('No result recorded')
    expect(rows[1].find('a').exists()).toBe(false)
  })

  it('hides the not-run card when empty', () => {
    expect(mountDetail(detail({ not_run: [] })).text()).not.toContain('Not run (')
  })

  it('reuses the failing list by platform and forwards its events', async () => {
    const w = mountDetail(detail({ failing_builds: [failure()] }))
    expect(w.findAll('[data-testid="failure-row"]')).toHaveLength(1)
    expect(w.get('[data-testid="platform-note"]').text()).toBe('2 of 8 platforms failed')
    expect(w.get('[data-testid="jenkins"]').text()).toBe('Jenkins #812 ↗')
    await w.get('[data-testid="mark-known"]').trigger('click')
    expect(w.emitted('mark')).toEqual([[failure()]])
    await w.get('[data-testid="open-project"]').trigger('click')
    expect(w.emitted('openProject')).toEqual([['ppg:staging:16']])
  })

  it('emits back', async () => {
    const w = mountDetail()
    await w.get('[data-testid="back"]').trigger('click')
    expect(w.emitted('back')).toHaveLength(1)
  })
})
