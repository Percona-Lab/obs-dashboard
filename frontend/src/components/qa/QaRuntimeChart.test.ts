// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaRuntimeChart from './QaRuntimeChart.vue'

const runtimes = [
  { started_at: '2026-11-27T02:00:00Z', manual: false, seconds: 5000, slow: false },
  { started_at: '2026-11-28T02:00:00Z', manual: true, seconds: 10000, slow: true },
]

describe('QaRuntimeChart', () => {
  it('draws a column per run, scaled to the longest, slow ones in the fail colour', () => {
    const w = mount(QaRuntimeChart, { props: { runtimes, median: 5000 } })
    const cols = w.findAll('[data-testid="runtime-col"]')
    expect(cols).toHaveLength(2)
    expect(cols[0].attributes('style')).toContain('height: 100px')
    expect(cols[1].attributes('style')).toContain('height: 200px')
    expect(cols[0].classes()).toContain('bg-info')
    expect(cols[1].classes()).toContain('bg-fail')
    expect(cols[1].attributes('data-slow')).toBe('true')
  })

  it('labels each column with its duration, date and manual flag', () => {
    const t = mount(QaRuntimeChart, { props: { runtimes, median: 5000 } }).text()
    expect(t).toContain('1h 23m')
    expect(t).toContain('2h 47m')
    expect(t).toContain('Fri 27 Nov')
    expect(t).toContain('Sat 28 Nov (manual)')
  })

  it('draws the dashed median line at the median height', () => {
    const line = mount(QaRuntimeChart, { props: { runtimes, median: 5000 } }).get('[data-testid="median-line"]')
    expect(line.attributes('style')).toContain('bottom: 100px')
    expect(line.classes()).toContain('border-dashed')
  })

  it('scales to the median when it is above every run, and omits the line without one', () => {
    const w = mount(QaRuntimeChart, { props: { runtimes, median: 20000 } })
    expect(w.get('[data-testid="median-line"]').attributes('style')).toContain('bottom: 200px')
    expect(w.findAll('[data-testid="runtime-col"]')[1].attributes('style')).toContain('height: 100px')
    expect(mount(QaRuntimeChart, { props: { runtimes, median: null } }).find('[data-testid="median-line"]').exists()).toBe(false)
  })

  it('is an image with an aria-label listing the runs', () => {
    const w = mount(QaRuntimeChart, { props: { runtimes, median: 5000 } }).get('[data-testid="runtime-chart"]')
    expect(w.attributes('role')).toBe('img')
    expect(w.attributes('aria-label')).toBe('Run times: Fri 27 Nov 1h 23m, Sat 28 Nov (manual) 2h 47m (slow); median 1h 23m')
  })
})
