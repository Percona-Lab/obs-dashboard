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
    expect(rows[0].get('[data-testid="status-pill"]').text()).toBe('pass')
    expect(rows[1].get('[data-testid="status-pill"]').text()).toBe('fail')
    expect(rows[1].text()).toContain('3 / 50 (2 new)')
    expect(rows[0].text()).toContain('2h 5m')
    expect(rows[0].text()).toContain('Thu 26 Nov')
  })

  it('marks a slow run', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ slow: true, slow_pct: 52 })] } })
    expect(w.text()).toContain('+52% slow')
  })

  it('shows a dash for a major with no results', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ status: 'none', total: 0, last_run_at: null, last_run_url: '', runtime_s: null, median_s: null, runs: [] })] } })
    const r = w.get('[data-testid="major-row-17"]')
    expect(r.get('[data-testid="status-pill"]').text()).toBe('none')
    expect(r.get('[data-testid="failing"]').text()).toBe('–')
    expect(r.get('[data-testid="runtime"]').text()).toBe('–')
  })

  it('emits select with the major when a row is clicked', async () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ major: '18' })] } })
    await w.get('[data-testid="major-row-18"]').trigger('click')
    expect(w.emitted('select')).toEqual([['18']])
  })

  it('links each run dot to its run, in a new tab, and ignores unsafe urls', async () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ runs: [
      { started_at: '2026-11-26T02:00:00Z', kind: 'pass', manual: false, url: 'https://github.com/o/r/actions/runs/1' },
      { started_at: '2026-11-25T02:00:00Z', kind: 'fail', manual: false, url: 'javascript:alert(1)' },
    ] })] } })
    const dots = w.findAll('[data-testid="run-dot"]')
    expect(dots).toHaveLength(2)
    expect(dots[0].element.tagName).toBe('A')
    expect(dots[0].attributes('href')).toBe('https://github.com/o/r/actions/runs/1')
    expect(dots[0].attributes('target')).toBe('_blank')
    expect(dots[0].attributes('rel')).toBe('noopener noreferrer')
    expect(dots[1].element.tagName).toBe('SPAN')
    await dots[0].trigger('click')
    expect(w.emitted('select')).toBeUndefined()
  })

  it('the row uses the same sm column template as the header', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row()] } })
    const tpl = (el: Element) => el.className.split(/\s+/).filter((c) => c.startsWith('sm:grid-cols-['))
    const head = tpl(w.get('div.hidden').element)
    expect(head).toHaveLength(1)
    expect(tpl(w.get('[data-testid="major-row-17"]').element)).toEqual(head)
    expect(w.get('[data-testid="major-row-17"]').classes()).not.toContain('sm:grid-cols-none')
  })

  it('a running row shows jobs done / total and keeps the failing total out of it', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ status: 'running', failing: 2, total: 50, jobs_done: 31, jobs_total: 52 })] } })
    const f = w.get('[data-testid="failing"]').text()
    expect(f).toBe('31 / 52 jobs')
  })

  it('a queued or finished row still shows failing / total', () => {
    const w = mount(QaMajorsTable, { props: { majors: [row({ status: 'fail', failing: 2, total: 50, jobs_done: 0, jobs_total: 0 })] } })
    expect(w.get('[data-testid="failing"]').text()).toBe('2 / 50')
  })
})
