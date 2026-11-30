// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaQueued from './QaQueued.vue'
import { activeRun } from './qaFixtures'

const runs = [activeRun({ queued: true, majors: ['19'] }), activeRun({ queued: true, majors: [], rerun: true, url: 'javascript:x' })]

describe('QaQueued', () => {
  it('lists each queued run with its wait and link', () => {
    const w = mount(QaQueued, { props: { runs, running: false } })
    const items = w.findAll('[data-testid="queued-run"]')
    expect(items).toHaveLength(2)
    expect(items[0].text()).toBe('PG 19 nightly · waiting 48m')
    expect(items[0].get('a').attributes('href')).toBe('https://github.com/o/r/actions/runs/9')
    expect(items[1].text()).toBe('Nightly (re-run) · waiting 48m')
    expect(items[1].find('a').exists()).toBe(false)
    expect(w.text()).toContain('Queued')
  })

  it('explains the wait differently when something is running', () => {
    expect(mount(QaQueued, { props: { runs, running: true } }).get('[data-testid="queued-note"]').text()).toBe('Nightlies run one at a time: these start when the running one ends.')
    expect(mount(QaQueued, { props: { runs, running: false } }).get('[data-testid="queued-note"]').text()).toBe("Nothing is running, so GitHub hasn't started these yet: usually no runner is free. Open a run to see why.")
  })
})
