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
    expect(a.text()).toBe('PG-2886')
    expect(a.attributes('href')).toBe('https://jira.example/browse/PG-2886')
    expect(a.attributes('rel')).toBe('noopener noreferrer')
  })

  it('describes the platforms per platform_state', () => {
    const text = (f: ReturnType<typeof failure>) => mount_([f], false).get('[data-testid="platforms"]').text()
    expect(text(failure({ failed_platforms: ['debian-12', 'rocky-9'], platform_count: 8 }))).toBe('2 of 8 platforms: debian-12, rocky-9')
    expect(text(failure({ platform_state: 'outside', failed_platforms: [] }))).toBe('Failed outside the platform stages')
    expect(text(failure({ platform_state: 'unknown', failed_platforms: [] }))).toBe('Platforms unknown')
    expect(text(failure({ platform_state: 'missing', failed_platforms: [] }))).toBe('Build no longer kept in Jenkins')
  })

  it('shows since date and run count', () => {
    expect(mount_([failure()], false).text()).toContain('27 Nov · 2 runs')
  })

  it('renders no link for an unsafe build url or ticket url', () => {
    const w = mount_([failure({ build_url: 'javascript:alert(1)' }), failure({ new: false, mark_id: 1, ticket: 'X-1', ticket_url: 'javascript:alert(2)', build_url: '' })], false)
    expect(w.find('a').exists()).toBe(false)
    expect(w.get('[data-testid="ticket"]').text()).toBe('X-1')
  })

  it('emits openProject when the project is clicked', async () => {
    const w = mount_([failure()], false)
    await w.get('[data-testid="open-project"]').trigger('click')
    expect(w.emitted('openProject')).toEqual([['ppg:staging:16']])
  })
})
