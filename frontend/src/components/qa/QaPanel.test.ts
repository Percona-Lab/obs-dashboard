// @vitest-environment jsdom
import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import QaPanel from './QaPanel.vue'
import { useQa, resetQaForTests } from '../../composables/useQa'
import { useAuth, resetAuthForTests } from '../../composables/useAuth'
import { dashboard, activeRun, failure } from './qaFixtures'
import type { QaDashboard } from '../../types/qa'

const setData = (d: QaDashboard) => { useQa().data.value = d; useQa().enabled.value = true }

beforeEach(() => { resetQaForTests(); resetAuthForTests() })
afterEach(() => { vi.unstubAllGlobals() })

describe('QaPanel', () => {
  it('shows the overview when no major is set', () => {
    setData(dashboard({ active: [activeRun()], warnings: ['Jenkins refused'] }))
    const w = mount(QaPanel, { props: { major: '' } })
    expect(w.text()).toContain('Mon PG 14 → Sat PG 19')
    expect(w.text()).toContain('refreshed 3 min ago')
    expect(w.text()).toContain('Jenkins refused')
    expect(w.findAll('[data-testid="running-banner"]')).toHaveLength(1)
    expect(w.findAll('[data-testid^="major-row-"]')).toHaveLength(2)
    expect(w.text()).toContain('Failing now')
    expect(w.find('[data-testid="major-detail"]').exists()).toBe(false)
  })

  it('dates the refresh from refreshed_at, not generated_at', () => {
    setData(dashboard({ generated_at: new Date().toISOString(), refreshed_at: new Date(Date.now() - 25 * 60_000).toISOString() }))
    expect(mount(QaPanel, { props: { major: '' } }).text()).toContain('refreshed 25 min ago')
    setData(dashboard({ refreshed_at: null }))
    expect(mount(QaPanel, { props: { major: '' } }).text()).toContain('not refreshed yet')
  })

  it('shows a load error, with the stale-data note only when there is data', () => {
    setData(dashboard())
    useQa().error.value = 'boom'
    const w = mount(QaPanel, { props: { major: '' } })
    expect(w.get('[data-testid="qa-load-error"]').text()).toBe('Could not load QA data: boom. Showing the last data loaded.')
    useQa().data.value = null
    const w2 = mount(QaPanel, { props: { major: '' } })
    expect(w2.get('[data-testid="qa-load-error"]').text()).toBe('Could not load QA data: boom.')
    useQa().error.value = ''
    expect(mount(QaPanel, { props: { major: '' } }).find('[data-testid="qa-load-error"]').exists()).toBe(false)
  })

  it('hides the passing-marks section when empty and shows it when not', () => {
    setData(dashboard())
    expect(mount(QaPanel, { props: { major: '' } }).text()).not.toContain('Known, passing now')
    setData(dashboard({ passing_marks: [{ mark_id: 3, ticket: 'PG-9', ticket_url: 'https://jira.example/PG-9', title: '', build_title: 'flaky build', all_majors: false, passing_runs: 4 }] }))
    const w = mount(QaPanel, { props: { major: '' } })
    expect(w.text()).toContain('Known, passing now')
    expect(w.text()).toContain('flaky build')
    expect(w.text()).toContain('passing for 4 runs')
    expect(w.text()).not.toContain('marked by')
    expect(w.text()).not.toContain('Clear')
    useAuth().user.value = 'bob'
    return w.vm.$nextTick().then(() => expect(w.text()).toContain('Clear'))
  })

  it('opens a major from its row and shows the detail when major is set', async () => {
    setData(dashboard())
    const w = mount(QaPanel, { props: { major: '' } })
    await w.get('[data-testid="major-row-16"]').trigger('click')
    expect(w.emitted('update:major')).toEqual([['16']])
    await w.setProps({ major: '16' })
    expect(w.find('[data-testid="major-detail"]').exists()).toBe(true)
    expect(w.find('[data-testid^="major-row-"]').exists()).toBe(false)
    await w.get('[data-testid="back"]').trigger('click')
    expect(w.emitted('update:major')![1]).toEqual([''])
  })

  it('falls back to the overview for an unknown major', () => {
    setData(dashboard())
    const w = mount(QaPanel, { props: { major: '99' } })
    expect(w.find('[data-testid="major-detail"]').exists()).toBe(false)
    expect(w.findAll('[data-testid^="major-row-"]')).toHaveLength(2)
  })

  it('forwards a project click as openBuilds', async () => {
    setData(dashboard())
    const w = mount(QaPanel, { props: { major: '' } })
    await w.get('[data-testid="open-project"]').trigger('click')
    expect(w.emitted('openBuilds')).toEqual([['ppg:staging:16']])
  })

  it('marks a failure through the dialog and closes it on success', async () => {
    setData(dashboard())
    useAuth().user.value = 'bob'
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ enabled: false }), text: async () => '' })
    vi.stubGlobal('fetch', fetchMock)
    const w = mount(QaPanel, { props: { major: '' } })
    await w.get('[data-testid="mark-known"]').trigger('click')
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    await w.get('form').trigger('submit')
    await flushPromises()
    const post = fetchMock.mock.calls.find((c) => c[1]?.method === 'POST')!
    expect(post[0]).toBe('/api/qa/known')
    expect(JSON.parse(post[1].body)).toMatchObject({ major: '16', all_majors: false, ticket: 'PG-1', key: failure().key })
    expect(w.find('form').exists()).toBe(false)
  })

  it('keeps the dialog open and shows the error when marking fails', async () => {
    setData(dashboard())
    useAuth().user.value = 'bob'
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 400, text: async () => 'bad ticket', json: async () => ({ error: 'bad ticket' }), headers: new Headers() }))
    const w = mount(QaPanel, { props: { major: '' } })
    await w.get('[data-testid="mark-known"]').trigger('click')
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    await w.get('form').trigger('submit')
    await flushPromises()
    expect(w.find('form').exists()).toBe(true)
    expect(w.get('[role="alert"]').text()).not.toBe('')
  })

  it('drops the dialog error from the page when the dialog is cancelled', async () => {
    setData(dashboard())
    useAuth().user.value = 'bob'
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 400, text: async () => 'bad ticket', json: async () => ({ error: 'bad ticket' }), headers: new Headers() }))
    const w = mount(QaPanel, { props: { major: '' } })
    await w.get('[data-testid="mark-known"]').trigger('click')
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    await w.get('form').trigger('submit')
    await flushPromises()
    await w.get('[data-testid="cancel"]').trigger('click')
    expect(w.find('form').exists()).toBe(false)
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })
})
