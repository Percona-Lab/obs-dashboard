// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaMajorsTable from './QaMajorsTable.vue'
import { row } from './qaFixtures'

describe('QaMajorsTable', () => {
  it('shows a row per major with status, failing counts and run time', () => {
    const w = mount(QaMajorsTable, { props: { majors: [
      row({ major: '19', status: 'pass' }),
      row({ major: '16', status: 'fail', failing: 3, total: 50, new: 2 }),
    ] } })
    const rows = w.findAll('[data-testid^="major-row-"]')
    expect(rows).toHaveLength(2)
    expect(rows[0].text()).toContain('PG 19')
    expect(rows[0].get('[data-testid="failing"]').text()).toBe('0 / 50')
    expect(rows[1].get('[data-testid="failing"]').text()).toBe('3 / 50')
    expect(rows[0].text()).toContain('2h 5m')
    expect(rows[0].get('[data-testid="last-run"]').text()).toBe('Thu 26 Nov')
    expect(w.text()).toContain('Majors')
    expect(w.text()).toContain('Last 5 runs: newest → oldest (nightly and manual)')
  })

  it('words the status cell per status', () => {
    const pill = (o: Parameters<typeof row>[0]) => mount(QaMajorsTable, { props: { majors: [row(o)] } })
    expect(pill({ status: 'pass' }).get('[data-testid="status-pill"]').text()).toBe('✓ All passing')
    const f = pill({ status: 'fail', failing: 3, new: 2 })
    expect(f.get('[data-testid="status-pill"]').text()).toBe('3 failing')
    expect(f.get('[data-testid="new-tag"]').text()).toBe('2 new')
    expect(pill({ status: 'fail', failing: 3, new: 0 }).find('[data-testid="new-tag"]').exists()).toBe(false)
    const k = pill({ status: 'known', failing: 2 })
    expect(k.get('[data-testid="status-pill"]').text()).toBe('2 failing · all known')
    expect(k.find('[data-testid="new-tag"]').exists()).toBe(false)
    expect(pill({ status: 'running', jobs_done: 31, jobs_total: 52 }).get('[data-testid="status-pill"]').text()).toBe('Running · 31 / 52')
    expect(pill({ status: 'queued' }).get('[data-testid="status-pill"]').text()).toBe('Queued')
    expect(pill({ status: 'none', runs: [] }).get('[data-testid="status-pill"]').text()).toBe('No runs yet')
  })

  it('shows a not-run tag that opens the detail, only when builds did not run', async () => {
    expect(mount(QaMajorsTable, { props: { majors: [row()] } }).find('[data-testid="not-run-tag"]').exists()).toBe(false)
    const w = mount(QaMajorsTable, { props: { majors: [row({ major: '18', not_run: 3 })] } })
    const tag = w.get('[data-testid="not-run-tag"]')
    expect(tag.text()).toBe('◌ 3 not run')
    await tag.trigger('click')
    expect(w.emitted('select')).toEqual([['18']])
  })

  it('marks a slow run against the median, and shows the median otherwise', () => {
    const slow = mount(QaMajorsTable, { props: { majors: [row({ slow: true, slow_pct: 52, median_s: 5100 })] } })
    expect(slow.get('[data-testid="runtime-note"]').text()).toBe('+52% vs median 1h 25m')
    expect(slow.get('[data-testid="runtime-note"]').classes()).toContain('text-warn')
    expect(mount(QaMajorsTable, { props: { majors: [row()] } }).get('[data-testid="runtime-note"]').text()).toBe('median 1h 57m')
  })

  it('shows the latest night under the last run when set', () => {
    const night = { started_at: '2026-11-28T02:00:00Z', kind: 'skipped' as const, manual: false, url: 'https://github.com/o/r/actions/runs/5' }
    const w = mount(QaMajorsTable, { props: { majors: [row({ latest_night: night })] } })
    const n = w.get('[data-testid="latest-night"]')
    expect(n.text()).toBe('Sat 28 Nov: skipped, nothing changed')
    expect(n.get('a').attributes('href')).toBe('https://github.com/o/r/actions/runs/5')
    expect(mount(QaMajorsTable, { props: { majors: [row()] } }).find('[data-testid="latest-night"]').exists()).toBe(false)
  })

  it('shows dashes for a major with no results and no details link', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ status: 'none', total: 0, last_run_at: null, last_run_url: '', runtime_s: null, median_s: null, runs: [] })] } })
    const r = w.get('[data-testid="major-row-17"]')
    expect(r.get('[data-testid="failing"]').text()).toBe('–')
    expect(r.get('[data-testid="runtime"]').text()).toBe('–')
    expect(r.find('[data-testid="details-link"]').exists()).toBe(false)
  })

  it('has a Details link that opens the major once', async () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ major: '18' })] } })
    const d = w.get('[data-testid="details-link"]')
    expect(d.text()).toBe('Details →')
    await d.trigger('click')
    expect(w.emitted('select')).toEqual([['18']])
  })

  it('shows the legend and the run-time rule', () => {
    const t = mount(QaMajorsTable, { props: { majors: [row()] } }).get('[data-testid="legend"]').text()
    for (const x of ['All passing', 'Known failures only (ticket open)', 'New failures', 'Running', 'Queued', 'Skipped (nothing changed)', "Run time flagged when ≥ 50% slower than the median of the major's last 5 runs"]) expect(t).toContain(x)
  })

  it('emits select with the major when a row is clicked', async () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ major: '18' })] } })
    await w.get('[data-testid="major-row-18"]').trigger('click')
    expect(w.emitted('select')).toEqual([['18']])
  })

  it('draws run squares with marks and labels, linked to the run, ignoring unsafe urls', async () => {
    const mk = (kind: 'pass' | 'fail' | 'known' | 'running' | 'queued' | 'skipped' | 'error', manual = false, url = 'https://github.com/o/r/actions/runs/1') => ({ started_at: '2026-11-26T02:00:00Z', kind, manual, url })
    const w = mount(QaMajorsTable, { props: { majors: [row({ runs: [mk('pass'), mk('fail', true, 'javascript:alert(1)'), mk('known'), mk('running'), mk('queued'), mk('skipped'), mk('error')] })] } })
    const sq = w.findAll('[data-testid="run-square"]')
    expect(sq.map((s) => s.text())).toEqual(['✓', '✕', 'K', '…', '⋯', '–', '!'])
    expect(sq[0].attributes('title')).toBe('Thu 26 Nov: all passing')
    expect(sq[0].attributes('aria-label')).toBe('Thu 26 Nov: all passing')
    expect(sq[1].attributes('title')).toBe('Thu 26 Nov: new failures (manual)')
    expect(sq[6].attributes('aria-label')).toBe('Thu 26 Nov: failed before any build ran')
    expect(sq[0].element.tagName).toBe('A')
    expect(sq[0].attributes('href')).toBe('https://github.com/o/r/actions/runs/1')
    expect(sq[0].attributes('target')).toBe('_blank')
    expect(sq[0].attributes('rel')).toBe('noopener noreferrer')
    expect(sq[0].classes()).toContain('rounded-[6px]')
    expect(sq[1].element.tagName).toBe('SPAN')
    await sq[0].trigger('click')
    expect(w.emitted('select')).toBeUndefined()
  })

  it('the row uses the same sm column template as the header', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row()] } })
    const tpl = (el: Element) => el.className.split(/\s+/).filter((c) => c.startsWith('sm:grid-cols-['))
    const head = tpl(w.get('div.hidden.sm\\:grid').element)
    expect(head).toHaveLength(1)
    expect(tpl(w.get('[data-testid="major-row-17"]').element)).toEqual(head)
    expect(w.get('[data-testid="major-row-17"]').classes()).not.toContain('sm:grid-cols-none')
  })

  it('a running row shows failing / total like any other', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ status: 'running', failing: 2, total: 50, jobs_done: 31, jobs_total: 52 })] } })
    expect(w.get('[data-testid="failing"]').text()).toBe('2 / 50')
  })
})
