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
    expect(w.get('[data-testid="qa-title"]').text()).toBe('Nightly QA')
    expect(w.get('[data-testid="qa-subtitle"]').text()).toBe('OBS ppg:staging · PG 16 – 17 · one major per night (Mon PG 14 → Sat PG 19)')
    expect(w.text()).toContain('updated 3 min ago')
    expect(w.text()).toContain('Refreshes every 10 min')
    expect(w.text()).toContain('Data: GitHub Actions (OBS Nightly QA runs) + Jenkins')
    expect(w.text()).toContain('Known failures are marked here by signed-in users')
    expect(w.text()).toContain('Jenkins refused')
    expect(w.findAll('[data-testid="running-banner"]')).toHaveLength(1)
    expect(w.findAll('[data-testid^="major-row-"]')).toHaveLength(2)
    expect(w.text()).toContain('Failing now')
    expect(w.find('[data-testid="major-detail"]').exists()).toBe(false)
  })

  it('dates the refresh from refreshed_at, not generated_at', () => {
    setData(dashboard({ generated_at: new Date().toISOString(), refreshed_at: new Date(Date.now() - 25 * 60_000).toISOString() }))
    expect(mount(QaPanel, { props: { major: '' } }).text()).toContain('updated 25 min ago')
    setData(dashboard({ refreshed_at: null }))
    expect(mount(QaPanel, { props: { major: '' } }).text()).toContain('not refreshed yet')
  })

  it('splits active runs into running blocks and one queued block', () => {
    setData(dashboard({ active: [activeRun(), activeRun({ queued: true, majors: ['19'] }), activeRun({ queued: true, majors: ['14'] })] }))
    const w = mount(QaPanel, { props: { major: '' } })
    expect(w.findAll('[data-testid="running-banner"]')).toHaveLength(1)
    expect(w.findAll('[data-testid="queued-block"]')).toHaveLength(1)
    expect(w.findAll('[data-testid="queued-run"]')).toHaveLength(2)
    expect(w.get('[data-testid="queued-note"]').text()).toContain('one at a time')
    setData(dashboard({ active: [activeRun({ queued: true })] }))
    const w2 = mount(QaPanel, { props: { major: '' } })
    expect(w2.find('[data-testid="running-banner"]').exists()).toBe(false)
    expect(w2.get('[data-testid="queued-note"]').text()).toContain('Nothing is running')
    setData(dashboard())
    expect(mount(QaPanel, { props: { major: '' } }).find('[data-testid="queued-block"]').exists()).toBe(false)
  })

  it('derives project families from details and falls back to ppg:staging', () => {
    setData(dashboard({ details: { '16': { ...dashboard().details['16'], projects: ['ppg:staging:16', 'ppg:devel:16'] } } }))
    expect(mount(QaPanel, { props: { major: '' } }).get('[data-testid="qa-subtitle"]').text()).toContain('OBS ppg:devel + ppg:staging ·')
  })

  it('filters the failing list with counts, and words the empty states', async () => {
    const known = failure({ new: false, mark_id: 2, ticket: 'PG-5', ticket_url: 'https://jira.example/PG-5', title: 'known one' })
    setData(dashboard({ failures: [failure(), failure({ title: 'second new' }), known] }))
    const w = mount(QaPanel, { props: { major: '' } })
    const btn = (id: string) => w.get(`[data-testid="filter-${id}"]`)
    expect(btn('all').text()).toBe('All · 3')
    expect(btn('new').text()).toBe('New · 2')
    expect(btn('known').text()).toBe('Known · 1')
    expect(btn('all').attributes('aria-pressed')).toBe('true')
    expect(w.findAll('[data-testid="failure-row"]')).toHaveLength(3)
    await btn('new').trigger('click')
    expect(btn('new').attributes('aria-pressed')).toBe('true')
    expect(btn('all').attributes('aria-pressed')).toBe('false')
    expect(w.findAll('[data-testid="failure-row"]')).toHaveLength(2)
    await btn('known').trigger('click')
    expect(w.findAll('[data-testid="failure-row"]')).toHaveLength(1)
    expect(w.get('[data-testid="failure-row"]').text()).toContain('known one')
    setData(dashboard({ failures: [failure()] }))
    await btn('known').trigger('click')
    expect(w.get('[data-testid="failing-empty"]').text()).toBe('Nothing in this filter.')
    setData(dashboard({ failures: [] }))
    await w.vm.$nextTick()
    expect(w.get('[data-testid="failing-empty"]').text()).toBe('Nothing failing.')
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

  it('lists marks that match no build, with Clear for signed-in users', async () => {
    setData(dashboard())
    expect(mount(QaPanel, { props: { major: '' } }).text()).not.toContain('not seen in recent runs')
    setData(dashboard({ unseen_marks: [{ mark_id: 5, ticket: 'PG-7', ticket_url: 'https://jira.example/PG-7', title: 'old name', build_title: 'p · ubi9-old', all_majors: true, passing_runs: 0 }] }))
    const w = mount(QaPanel, { props: { major: '' } })
    const row = w.get('[data-testid="unseen-mark"]')
    expect(w.text()).toContain('Known, not seen in recent runs')
    expect(row.text()).toContain('old name')
    expect(row.text()).toContain('p · ubi9-old · all majors')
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
