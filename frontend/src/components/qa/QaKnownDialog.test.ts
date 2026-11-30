// @vitest-environment jsdom
import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import QaKnownDialog from './QaKnownDialog.vue'
import { failure } from './qaFixtures'

describe('QaKnownDialog', () => {
  it('disables submit until a ticket is entered', async () => {
    const w = mount(QaKnownDialog, { props: { failure: failure(), error: '' } })
    const submit = w.get('[data-testid="submit"]')
    expect(submit.attributes('disabled')).toBeDefined()
    await w.get('[data-testid="ticket-input"]').setValue('  ')
    expect(submit.attributes('disabled')).toBeDefined()
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    expect(submit.attributes('disabled')).toBeUndefined()
  })

  it('prefills the title with the build title and emits the request', async () => {
    const f = failure()
    const w = mount(QaKnownDialog, { props: { failure: f, error: '' } })
    expect((w.get('[data-testid="title-input"]').element as HTMLInputElement).value).toBe(f.build_title)
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    await w.get('form').trigger('submit')
    expect(w.emitted('submit')).toEqual([[{ key: f.key, major: '16', all_majors: false, ticket: 'PG-1', title: f.build_title }]])
  })

  it('can mark all majors', async () => {
    const w = mount(QaKnownDialog, { props: { failure: failure(), error: '' } })
    await w.get('[data-testid="ticket-input"]').setValue('PG-1')
    await w.get('[data-testid="scope-all"]').setValue(true)
    await w.get('form').trigger('submit')
    expect((w.emitted('submit')![0][0] as { all_majors: boolean }).all_majors).toBe(true)
  })

  it('shows the server error and emits cancel', async () => {
    const w = mount(QaKnownDialog, { props: { failure: failure(), error: 'ticket not allowed' } })
    expect(w.get('[role="alert"]').text()).toBe('ticket not allowed')
    await w.get('[data-testid="cancel"]').trigger('click')
    expect(w.emitted('cancel')).toHaveLength(1)
  })
})
