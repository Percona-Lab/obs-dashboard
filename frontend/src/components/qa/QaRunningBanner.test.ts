// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaRunningBanner from './QaRunningBanner.vue'
import { activeRun } from './qaFixtures'

describe('QaRunningBanner', () => {
  it('summarises a running nightly', () => {
    const w = mount(QaRunningBanner, { props: { run: activeRun() } })
    expect(w.text()).toContain('Running now')
    expect(w.get('[data-testid="run-name"]').text()).toBe('PG 18 nightly')
    expect(w.text()).toContain('31 / 52 done')
    expect(w.get('[data-testid="failing-so-far"]').text()).toBe('2 failing so far')
    expect(w.get('[data-testid="failing-so-far"]').classes()).toContain('text-fail')
    expect(w.text()).toContain('started 48m ago')
    const bar = w.get('[data-testid="progress"]')
    expect(bar.attributes('aria-label')).toBe('31 of 52 builds done')
    expect(bar.get('div').attributes('style')).toContain('width: 60%')
    const a = w.get('a')
    expect(a.attributes('href')).toBe('https://github.com/o/r/actions/runs/9')
  })

  it('names re-runs and runs without a major, and colours zero failures as ok', () => {
    const w = mount(QaRunningBanner, { props: { run: activeRun({ majors: [], rerun: true, failing: 0 }) } })
    expect(w.get('[data-testid="run-name"]').text()).toBe('Nightly (re-run)')
    expect(w.get('[data-testid="failing-so-far"]').classes()).toContain('text-ok')
    expect(mount(QaRunningBanner, { props: { run: activeRun({ majors: ['17', '18'] }) } }).get('[data-testid="run-name"]').text()).toBe('PG 17, 18 nightly')
  })

  it('lists jobs with GitHub and Jenkins links when expanded', async () => {
    const w = mount(QaRunningBanner, { props: { run: activeRun() } })
    expect(w.findAll('[data-testid="job-row"]')).toHaveLength(0)
    await w.get('[data-testid="toggle-jobs"]').trigger('click')
    const jobs = w.findAll('[data-testid="job-row"]')
    expect(jobs).toHaveLength(2)
    expect(jobs[0].text()).toContain('OBS QA / pg18-a')
    const links = jobs[0].findAll('a')
    expect(links.map((a) => a.attributes('href'))).toEqual(['https://github.com/o/r/jobs/1', 'https://jenkins.example/job/a/1/'])
    expect(links.every((a) => a.attributes('target') === '_blank' && a.attributes('rel') === 'noopener noreferrer')).toBe(true)
    expect(jobs[1].findAll('a')).toHaveLength(1)
  })
})
