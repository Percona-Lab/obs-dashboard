// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaRunningBanner from './QaRunningBanner.vue'
import { activeRun } from './qaFixtures'

describe('QaRunningBanner', () => {
  it('summarises a running nightly', () => {
    const w = mount(QaRunningBanner, { props: { run: activeRun() } })
    expect(w.text()).toContain('PG 18 · 31 / 52 jobs · 2 failing')
    expect(w.text()).toContain('48m')
  })

  it('says Queued for a queued run', () => {
    const w = mount(QaRunningBanner, { props: { run: activeRun({ queued: true, done: 0, failing: 0 }) } })
    expect(w.text()).toContain('Queued')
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
