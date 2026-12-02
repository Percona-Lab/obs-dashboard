// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaFailingList from './QaFailingList.vue'
import { failure } from './qaFixtures'

const known = failure({ new: false, mark_id: 5, ticket: 'PG-2886', ticket_url: 'https://jira.example/browse/PG-2886', title: 'decrypt flake', major: '17' })
const mount_ = (failures: ReturnType<typeof failure>[], signedIn: boolean) => mount(QaFailingList, { props: { failures, signedIn } })

describe('QaFailingList', () => {
  it('offers Mark known on NEW rows and Clear on KNOWN rows only when signed in', () => {
    const out = mount_([failure(), known], false)
    expect(out.text()).not.toContain('Mark known')
    expect(out.text()).not.toContain('Clear')
    const inn = mount_([failure(), known], true)
    const [n, k] = inn.findAll('[data-testid="failure-row"]')
    expect(n.text()).toContain('NEW')
    expect(n.text()).toContain('Mark known')
    expect(n.text()).not.toContain('Clear')
    expect(k.text()).toContain('KNOWN')
    expect(k.text()).toContain('Clear')
    expect(k.text()).not.toContain('Mark known')
  })

  it('does not offer Mark known for a failure that cannot be marked yet', () => {
    const w = mount_([failure({ markable: false })], true)
    expect(w.find('[data-testid="mark-known"]').exists()).toBe(false)
    expect(w.get('[data-testid="mark-later"]').text()).toContain('after the next PG 16 nightly')
  })

  it('emits mark and clear', async () => {
    const w = mount_([failure(), known], true)
    await w.get('[data-testid="mark-known"]').trigger('click')
    expect(w.emitted('mark')?.[0]).toEqual([failure()])
    await w.get('[data-testid="clear-mark"]').trigger('click')
    expect(w.emitted('clear')).toEqual([[5]])
  })

  it('links the ticket for a known failure', () => {
    const w = mount_([known], false)
    const a = w.get('[data-testid="ticket"]')
    expect(a.text()).toBe('KNOWN · PG-2886 ↗')
    expect(a.attributes('href')).toBe('https://jira.example/browse/PG-2886')
    expect(a.attributes('rel')).toBe('noopener noreferrer')
  })

  it('words the tag and the job line per new/known', () => {
    const n = mount_([failure()], false)
    expect(n.get('[data-testid="tag"]').text()).toBe('NEW · no ticket')
    expect(n.get('[data-testid="platforms"]').text()).toBe('ppg-qa · rocky-9, debian-12')
    const k = mount_([known], false)
    expect(k.get('[data-testid="platforms"]').text()).toBe('pg_repack-parallel · rocky-9 · rocky-9, debian-12')
    expect(mount_([failure({ failed_platforms: [] })], false).get('[data-testid="platforms"]').text()).toBe('ppg-qa · platforms unknown')
  })

  it('shows PG major, title with the project tag, and since', () => {
    const w = mount_([failure()], false)
    expect(w.text()).toContain('PG 16')
    expect(w.text()).toContain('pg_repack-parallel · rocky-9')
    expect(w.get('[data-testid="open-project"]').text()).toBe('ppg:staging:16')
    expect(w.get('[data-testid="since"]').text()).toBe('Failing since27 Nov · 2 runs')
    expect(mount_([failure({ since: null, since_runs: 0 })], false).get('[data-testid="since"]').text()).toContain('–')
  })

  it('links Jenkins with the build number', () => {
    const a = mount_([failure()], false).get('[data-testid="jenkins"]')
    expect(a.text()).toBe('Jenkins #812 ↗')
    expect(a.attributes('href')).toBe('https://jenkins.example/job/x/812/')
    expect(a.attributes('target')).toBe('_blank')
  })

  it('platform variant: chips per platform and the note per state', () => {
    const mountP = (f: ReturnType<typeof failure>) => mount(QaFailingList, { props: { failures: [f], signedIn: false, variant: 'platform' } })
    const w = mountP(failure())
    expect(w.findAll('[data-testid="platform-chip"]').map((c) => c.text())).toEqual(['rocky-9 ✕', 'debian-12 ✕'])
    expect(w.get('[data-testid="platform-note"]').text()).toBe('2 of 8 platforms failed')
    expect(w.get('[data-testid="tag"]').text()).toBe('NEW')
    expect(w.get('[data-testid="platforms"]').text()).toBe('ppg-qa · failing since 27 Nov · 2 runs')
    expect(mountP(failure({ failed_platforms: ['a'], platform_count: 0 })).get('[data-testid="platform-note"]').text()).toBe('1 platform failed')
    const note = (state: 'outside' | 'unknown' | 'missing') => mountP(failure({ platform_state: state, failed_platforms: [] })).get('[data-testid="platform-note"]').text()
    expect(note('outside')).toBe('Failed outside the platform stages (e.g. setup or clean-up)')
    expect(note('unknown')).toBe('Which platforms failed is not known (no data from Jenkins)')
    expect(note('missing')).toBe('This build is no longer kept in Jenkins')
    expect(mountP(failure({ failed_platforms: [], platform_state: 'unknown' })).find('[data-testid="platform-chip"]').exists()).toBe(false)
  })

  it('renders no link for an unsafe build url or ticket url', () => {
    const w = mount_([failure({ build_url: 'javascript:alert(1)' }), failure({ new: false, mark_id: 1, ticket: 'X-1', ticket_url: 'javascript:alert(2)', build_url: '' })], false)
    expect(w.find('a').exists()).toBe(false)
    expect(w.get('[data-testid="ticket"]').text()).toBe('KNOWN · X-1')
  })

  it('emits openProject when the project is clicked', async () => {
    const w = mount_([failure()], false)
    await w.get('[data-testid="open-project"]').trigger('click')
    expect(w.emitted('openProject')).toEqual([['ppg:staging:16']])
  })
})
