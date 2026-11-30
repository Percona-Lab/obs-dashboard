// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaMajorDetail from './QaMajorDetail.vue'
import { detail, row, failure } from './qaFixtures'

const mountDetail = (d = detail(), signedIn = true) => mount(QaMajorDetail, { props: { detail: d, row: row({ major: '16', status: 'fail' }), signedIn } })

describe('QaMajorDetail', () => {
  it('lists the run times with slow runs marked', () => {
    const w = mountDetail()
    const rt = w.findAll('[data-testid="runtime-row"]')
    expect(rt).toHaveLength(2)
    expect(rt[0].text()).toContain('2h 10m')
    expect(rt[0].text()).toContain('slow')
    expect(rt[1].text()).toContain('1h 25m')
    expect(rt[1].text()).not.toContain('slow')
  })

  it('shows the slowest build with its usual time', () => {
    const t = mountDetail().get('[data-testid="slowest"]').text()
    expect(t).toContain('pg_tde-long')
    expect(t).toContain('1h 0m')
    expect(t).toContain('usually 30m')
  })

  it('lists builds that did not run with error and job link, with a fallback text', () => {
    const w = mountDetail(detail({ not_run: [
      { label: 'tde-rocky', pipeline: 'ppg-tde', error: 'Jenkins timeout', job_url: 'https://github.com/o/r/jobs/7' },
      { label: 'plain', pipeline: 'ppg', error: '', job_url: 'javascript:alert(1)' },
    ] }))
    const rows = w.findAll('[data-testid="not-run-row"]')
    expect(rows[0].text()).toContain('Jenkins timeout')
    expect(rows[0].get('a').attributes('href')).toBe('https://github.com/o/r/jobs/7')
    expect(rows[1].text()).toContain('No result recorded')
    expect(rows[1].find('a').exists()).toBe(false)
  })

  it('reuses the failing list and forwards its events', async () => {
    const w = mountDetail(detail({ failing_builds: [failure()] }))
    expect(w.findAll('[data-testid="failure-row"]')).toHaveLength(1)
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
