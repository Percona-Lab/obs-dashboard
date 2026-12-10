// @vitest-environment jsdom
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import ReleaseQaStep from './ReleaseQaStep.vue'
import type { Lane, QAKind, QAKindName, QAKindState, ReleaseState } from '../../types/release'

const act = vi.fn(() => Promise.resolve(true))
const rerunQa = vi.fn(() => Promise.resolve(true))
const pending = ref('')
vi.mock('../../composables/useRelease', () => ({ useRelease: () => ({ act, rerunQa, busy: ref(false), pending }) }))

const lane = (o: Partial<Lane>): Lane => ({ kind: 'packages', name: 'l', unit: 'u', jenkins_url: '', url: 'https://github.com/j/1', state: 'success', ...o })
type QA = NonNullable<ReleaseState['qa']>
type QAIn = Pick<QA, 'state' | 'lanes'> & Partial<QA>
const ticked = (w: ReturnType<typeof mountQ>, k: string) => (w.get(`[data-testid="qa-kind-${k}"]`).element as HTMLInputElement).checked
// Every kind not_started unless given.
const kinds = (s: Partial<Record<QAKindName, QAKindState>> = {}, extra: Partial<Record<QAKindName, Partial<QAKind>>> = {}): QAKind[] =>
  (['packages', 'tarballs', 'containers'] as QAKindName[]).map((kind) => ({ kind, state: s[kind] ?? 'not_started', error: '', url: '', ...extra[kind] }))
// Without kinds: the packages kind follows the overall state, the others were not started.
const defaultKinds = (state: QA['state']) => kinds(state === 'waiting' ? {} : { packages: state })
const rel = (qaIn: QAIn, o: Partial<ReleaseState> = {}): ReleaseState => { const qa: QA = { error: '', kinds: defaultKinds(qaIn.state), ...qaIn }; return {
  id: 'r1', branch: 'b', pr: 5, pr_url: '', head_sha: 'abc', step: 'qa', dashboard: true,
  units: [{ unit: 'u', release_project: '', release_dir: '', release_id: '18.6-6', tag: '', changelog: '', generated: null }],
  cut: null, sync_state: 'success', sync_url: '', sync_error: '', sync: [], removals: [], qa, final: null, started_by: '', started_at: null, actions: [], cut_units: [], pr_error: '', ...o,
} }
const mountQ = (qa: QAIn, o: Partial<ReleaseState> = {}) => mount(ReleaseQaStep, { props: { release: rel(qa, o) }, attachTo: document.body })

beforeEach(() => { vi.clearAllMocks(); pending.value = ''; document.body.innerHTML = '' })

describe('ReleaseQaStep', () => {
  it('shows a spinner in the button whose action is in flight, and only there', async () => {
    const spins = (w: ReturnType<typeof mountQ>, id: string) => w.get(`[data-testid="${id}"]`).find('[data-testid="spinner"]').exists()
    const waiting = mountQ({ state: 'waiting', lanes: [] })
    expect(spins(waiting, 'approve-qa')).toBe(false)
    pending.value = 'approve-qa'
    await waiting.vm.$nextTick()
    expect(spins(waiting, 'approve-qa')).toBe(true)
    expect(waiting.get('[data-testid="approve-qa"]').attributes('aria-busy')).toBe('true')

    pending.value = 'release'
    const finished = mountQ({ state: 'finished', lanes: [lane({ state: 'success' })] })
    expect(spins(finished, 'release')).toBe(true)

    pending.value = 'retry-qa'
    const failed = mountQ({ state: 'failure', lanes: [] })
    expect(spins(failed, 'retry-qa')).toBe(true)
    pending.value = 'abandon'
    await failed.vm.$nextTick()
    expect(spins(failed, 'retry-qa')).toBe(false)
  })

  it('says there are no QA tests when QA finished without a single lane, and lets the user release', async () => {
    const w = mountQ({ state: 'finished', lanes: [], kinds: kinds({ packages: 'nothing', tarballs: 'nothing', containers: 'nothing' }) })
    expect(w.get('[data-testid="qa-none"]').text()).toContain('No QA tests are defined for this release')
    expect(w.find('[data-testid="qa-counts"]').exists()).toBe(false)
    expect(w.find('[data-testid="qa-starting"]').exists()).toBe(false)
    expect(w.find('[data-testid="spinner"]').exists()).toBe(false)
    const btn = w.get('[data-testid="release"]')
    expect((btn.element as HTMLButtonElement).disabled).toBe(false)
    await btn.trigger('click')
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('No QA tests ran for this release.')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', false)
  })

  it('spins on lanes that have not finished and while QA has not produced lanes yet', () => {
    const w = mountQ({ state: 'running', lanes: [lane({ name: 'a', state: 'running' }), lane({ name: 'b', state: 'queued' }), lane({ name: 'c', state: 'success' })] })
    expect(w.findAll('[data-testid="lane-running"] [data-testid="spinner"]')).toHaveLength(2)
    expect(w.find('[data-testid="qa-starting"]').exists()).toBe(false)

    const starting = mountQ({ state: 'running', lanes: [] })
    expect(starting.get('[data-testid="qa-starting"]').text()).toContain('Waiting for QA to start')
    expect(starting.find('[data-testid="qa-starting"] [data-testid="spinner"]').exists()).toBe(true)

    const done = mountQ({ state: 'finished', lanes: [lane({ name: 'c', state: 'success' })] })
    expect(done.find('[data-testid="spinner"]').exists()).toBe(false)
  })

  it('links failed lanes to Jenkins and falls back to the GitHub job', () => {
    const w = mountQ({ state: 'finished', lanes: [
      lane({ name: 'a', state: 'failure', jenkins_url: 'https://jenkins/job/a' }),
      lane({ name: 'b', state: 'failure', jenkins_url: '', url: 'https://github.com/j/b' }),
    ] })
    const links = w.findAll('[data-testid="lane-failed"] a')
    expect(links[0].text()).toBe('Jenkins job ↗')
    expect(links[0].attributes('href')).toBe('https://jenkins/job/a')
    expect(links[0].attributes('target')).toBe('_blank')
    expect(links[1].text()).toBe('GitHub job ↗')
    expect(links[1].attributes('href')).toBe('https://github.com/j/b')
  })

  it('groups lanes by unit with failed first and passed collapsed', async () => {
    const w = mountQ({ state: 'finished', lanes: [
      lane({ name: 'ok1', unit: 'u' }), lane({ name: 'bad', unit: 'u', state: 'failure' }),
      lane({ name: 'ok2', unit: 'u' }), lane({ name: 'x', unit: '' }),
    ] })
    const titles = w.findAll('[data-testid="qa-group-title"]').map((t) => t.text())
    expect(titles).toEqual(['18.6-6', 'Other'])
    expect(w.get('[data-testid="qa-counts"]').text()).toContain('3 passed')
    expect(w.get('[data-testid="qa-counts"]').text()).toContain('1 failed')
    expect(w.find('[data-testid="lane-passed"]').exists()).toBe(false)
    const t = w.get('[data-testid="toggle-passed"]')
    expect(t.text()).toBe('2 passed lanes · show')
    await t.trigger('click')
    expect(w.findAll('[data-testid="lane-passed"]')).toHaveLength(2)
  })

  it('release is disabled while QA is running', () => {
    const w = mountQ({ state: 'running', lanes: [lane({ state: 'running' })] })
    expect((w.get('[data-testid="release"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('release with failed lanes needs "Release anyway" and sends confirm_failed', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ name: 'bad-lane', state: 'failure' })] })
    await w.get('[data-testid="release"]').trigger('click')
    expect(act).not.toHaveBeenCalled()
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('bad-lane')
    expect(w.get('[data-testid="confirm-ok"]').text()).toBe('Release anyway')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', true)
  })

  it('release uses the head shown when the dialog opened', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({})] })
    await w.get('[data-testid="release"]').trigger('click')
    await w.setProps({ release: rel({ state: 'finished', lanes: [lane({})] }, { head_sha: 'moved' }) })
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', false)
  })

  it('release without failures sends confirm_failed false', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({})] })
    await w.get('[data-testid="release"]').trigger('click')
    expect(act).not.toHaveBeenCalled()
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', false)
  })

  it('approve QA is offered only while a kind is not started', async () => {
    const w = mountQ({ state: 'waiting', lanes: [] }, { removals: [{ project: 'p:rel', item: 'package six' }] })
    expect(w.text()).toContain('Releasing will remove 1 item from p:rel')
    expect(w.text()).toContain('Adds one qa-release-<kind> label per ticked kind to the PR.')
    expect(w.text()).not.toContain('Adds the qa-release label')
    await w.get('[data-testid="approve-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'approve-qa', 'abc', false, ['packages', 'tarballs', 'containers'])
    const r = mountQ({ state: 'running', lanes: [lane({ state: 'running' })], kinds: kinds({ packages: 'running', tarballs: 'running', containers: 'starting' }) })
    expect(r.find('[data-testid="approve-qa"]').exists()).toBe(false)
    expect(r.find('[data-testid="qa-kinds"]').exists()).toBe(false)
  })

  it('ticks every kind by default and sends them all', async () => {
    const w = mountQ({ state: 'waiting', lanes: [] })
    expect(w.get('[data-testid="qa-kinds"]').text()).toContain('Run QA for:')
    for (const k of ['packages', 'tarballs', 'containers']) {
      const box = w.get(`[data-testid="qa-kind-${k}"]`)
      expect(box.attributes('type')).toBe('checkbox')
      expect((box.element as HTMLInputElement).checked).toBe(true)
      expect((box.element as HTMLInputElement).disabled).toBe(false)
    }
    expect(w.get('[data-testid="qa-kinds"]').findAll('label').map((l) => l.text())).toEqual(['Packages', 'Tarballs', 'Containers'])
    expect(w.get('[data-testid="approve-qa"]').text()).toBe('Approve & run QA')
    await w.get('[data-testid="approve-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'approve-qa', 'abc', false, ['packages', 'tarballs', 'containers'])
  })

  it('sends only the ticked kinds', async () => {
    const w = mountQ({ state: 'waiting', lanes: [] })
    await w.get('[data-testid="qa-kind-packages"]').setValue(false)
    await w.get('[data-testid="qa-kind-tarballs"]').setValue(false)
    await w.get('[data-testid="approve-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'approve-qa', 'abc', false, ['containers'])
  })

  it('disables the button when nothing is ticked', async () => {
    const w = mountQ({ state: 'waiting', lanes: [] })
    for (const k of ['packages', 'tarballs', 'containers']) await w.get(`[data-testid="qa-kind-${k}"]`).setValue(false)
    expect((w.get('[data-testid="approve-qa"]').element as HTMLButtonElement).disabled).toBe(true)
    await w.get('[data-testid="qa-kind-tarballs"]').setValue(true)
    expect((w.get('[data-testid="approve-qa"]').element as HTMLButtonElement).disabled).toBe(false)
  })

  it('locks started kinds and offers the rest', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ kind: 'containers' })], kinds: kinds({ containers: 'finished' }) })
    const box = w.get('[data-testid="qa-kind-containers"]').element as HTMLInputElement
    expect(box.checked).toBe(true)
    expect(box.disabled).toBe(true)
    expect(ticked(w, 'packages')).toBe(true)
    expect(w.get('[data-testid="approve-qa"]').text()).toBe('Run selected')
    await w.get('[data-testid="approve-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'approve-qa', 'abc', false, ['packages', 'tarballs'])
  })

  it('says what was not tested', () => {
    const one = mountQ({ state: 'finished', lanes: [], kinds: kinds({ containers: 'finished' }) })
    expect(one.get('[data-testid="qa-partial"]').text()).toBe('Only the containers QA tests were run. Packages and tarballs in this release were not tested.')
    const two = mountQ({ state: 'finished', lanes: [], kinds: kinds({ packages: 'finished', containers: 'finished' }) })
    expect(two.get('[data-testid="qa-partial"]').text()).toBe('Only the packages and containers QA tests were run. Tarballs in this release were not tested.')
    expect(mountQ({ state: 'waiting', lanes: [] }).find('[data-testid="qa-partial"]').exists()).toBe(false)
  })

  it('does not say nothing is defined while a kind is not started', () => {
    const some = mountQ({ state: 'finished', lanes: [], kinds: kinds({ containers: 'nothing' }) })
    expect(some.find('[data-testid="qa-none"]').exists()).toBe(false)
    const all = mountQ({ state: 'finished', lanes: [], kinds: kinds({ packages: 'nothing', tarballs: 'nothing', containers: 'nothing' }) })
    expect(all.find('[data-testid="qa-none"]').exists()).toBe(true)
  })

  it('does not show the partial notice while a kind is still going', () => {
    const w = mountQ({ state: 'running', lanes: [], kinds: kinds({ containers: 'running' }) })
    expect(w.find('[data-testid="qa-partial"]').exists()).toBe(false)
  })

  it('hides the checkbox row and the notice once every kind was started', () => {
    const w = mountQ({ state: 'running', lanes: [], kinds: kinds({ packages: 'running', tarballs: 'starting', containers: 'nothing' }) })
    expect(w.find('[data-testid="qa-kinds"]').exists()).toBe(false)
    expect(w.find('[data-testid="qa-partial"]').exists()).toBe(false)
  })

  it('repeats the notice in the release dialog', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ kind: 'containers' })], kinds: kinds({ containers: 'finished' }) })
    await w.get('[data-testid="release"]').trigger('click')
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('Only the containers QA tests were run. Packages and tarballs in this release were not tested.')
  })

  it('shows each started kind with its own lanes', () => {
    const w = mountQ({ state: 'running', lanes: [lane({ name: 'pkg-lane', state: 'running' }), lane({ name: 'ctr-lane', kind: 'containers', state: 'failure' })],
      kinds: kinds({ packages: 'running', containers: 'finished' }, { containers: { url: 'https://github.com/o/r/actions/runs/9' } }) })
    const sections = w.findAll('[data-testid="qa-kind-section"]')
    expect(sections).toHaveLength(2)
    expect(sections[0].text()).toContain('Packages · running')
    expect(sections[0].text()).toContain('pkg-lane')
    expect(sections[0].text()).not.toContain('ctr-lane')
    expect(sections[1].text()).toContain('Containers · finished')
    expect(sections[1].text()).toContain('ctr-lane')
    expect(sections[1].get('a').attributes('href')).toBe('https://github.com/o/r/actions/runs/9')
    expect(sections[1].get('a').text()).toBe('View the run on GitHub')
    expect(sections[0].find('a').exists()).toBe(false)
  })

  it('shows nothing to test for a kind without lanes', () => {
    const w = mountQ({ state: 'finished', lanes: [], kinds: kinds({ packages: 'nothing' }) })
    expect(w.get('[data-testid="qa-kind-section"]').text()).toContain('Packages · nothing to test')
  })

  it('offers retry when a kind failed to start while another runs', async () => {
    const w = mountQ({ state: 'running', lanes: [lane({ kind: 'containers', state: 'running' })],
      kinds: kinds({ packages: 'failure', containers: 'running' }, { packages: { error: 'Labelling the PR failed.' } }) })
    const sections = w.findAll('[data-testid="qa-kind-section"]')
    expect(sections[0].text()).toContain('Packages · failed to start')
    expect(sections[0].get('[data-testid="qa-failed"]').text()).toBe('Labelling the PR failed.')
    await w.get('[data-testid="retry-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'retry-qa', 'abc')
  })

  it('offers re-run only for lanes of a finished kind', () => {
    const w = mountQ({ state: 'running', lanes: [lane({ name: 'ctr', kind: 'containers', state: 'failure' }), lane({ name: 'pkg', kind: 'packages', state: 'failure' })],
      kinds: kinds({ packages: 'running', containers: 'finished' }) })
    const sections = w.findAll('[data-testid="qa-kind-section"]')
    expect(sections[1].find('[data-testid="rerun-lane"]').exists()).toBe(true)
    expect(sections[0].find('[data-testid="rerun-lane"]').exists()).toBe(false)
    expect(w.findAll('[data-testid="rerun-lane"]')).toHaveLength(1)
    expect(w.find('[data-testid="rerun-all"]').exists()).toBe(true)
  })

  it('treats a payload without kinds as having none', () => {
    const w = mountQ({ state: 'finished', lanes: [lane({})], kinds: undefined as unknown as QAKind[] })
    expect(w.find('[data-testid="qa-kind-section"]').exists()).toBe(false)
    expect(w.find('[data-testid="qa-kinds"]').exists()).toBe(false)
  })

  it('confirming after QA went back to running does not release', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({})] })
    await w.get('[data-testid="release"]').trigger('click')
    await w.setProps({ release: rel({ state: 'running', lanes: [lane({ state: 'running' })] }) })
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).not.toHaveBeenCalled()
    expect(w.find('[data-testid="release-confirm"]').exists()).toBe(false)
  })

  it('an unfinished lane counts as failed for the confirmation', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ name: 'odd-lane', state: 'running' })] })
    await w.get('[data-testid="release"]').trigger('click')
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('odd-lane')
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('did not finish')
    expect(w.get('[data-testid="confirm-ok"]').text()).toBe('Release anyway')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', true)
  })

  it('says why a kind could not start, links to its run and offers Retry QA', async () => {
    const w = mountQ({ state: 'failure', lanes: [], error: 'QA could not start.', kinds: kinds({ packages: 'failure', tarballs: 'failure', containers: 'failure' }, { packages: { error: 'QA could not start.', url: 'https://github.com/o/r/actions/runs/11' } }) })
    const box = w.get('[data-testid="qa-kind-section"]')
    expect(box.get('[data-testid="qa-failed"]').text()).toContain('QA could not start.')
    expect(box.get('a').attributes('href')).toBe('https://github.com/o/r/actions/runs/11')
    expect(box.get('a').attributes('rel')).toBe('noopener noreferrer')
    expect(w.get('[data-testid="release"]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-testid="approve-qa"]').exists()).toBe(false)
    await w.get('[data-testid="retry-qa"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'retry-qa', 'abc')
  })

  it('a fork release gets no Retry QA', () => {
    const w = mountQ({ state: 'failure', lanes: [], error: 'The download servers did not serve the pre-release in time.', kinds: kinds() }, { dashboard: false })
    expect(w.get('[data-testid="qa-error"]').text()).toContain('The download servers did not serve the pre-release in time.')
    expect(w.find('[data-testid="qa-error"] a').exists()).toBe(false)
    expect(w.find('[data-testid="retry-qa"]').exists()).toBe(false)
  })

  it('offers Skip QA while QA has not finished, behind a warning the user must confirm', async () => {
    for (const qa of [{ state: 'waiting', lanes: [] }, { state: 'running', lanes: [lane({ state: 'running' })] }, { state: 'failure', lanes: [] }] as QAIn[]) {
      document.body.innerHTML = ''
      act.mockClear()
      const w = mountQ(qa)
      expect(w.find('[data-testid="qa-skipped"]').exists()).toBe(false)
      await w.get('[data-testid="skip-qa"]').trigger('click')
      expect(act).not.toHaveBeenCalled()
      const dlg = w.get('[data-testid="release-confirm"]')
      expect(dlg.get('[data-testid="confirm-warning"]').text()).toContain('will not be tested')
      await w.get('[data-testid="confirm-cancel"]').trigger('click')
      expect(act).not.toHaveBeenCalled()
      expect(w.find('[data-testid="release-confirm"]').exists()).toBe(false)
      await w.get('[data-testid="skip-qa"]').trigger('click')
      await w.get('[data-testid="confirm-ok"]').trigger('click')
      expect(act).toHaveBeenCalledWith('r1', 'skip-qa', 'abc')
    }
  })

  it('does not offer Skip QA once QA finished, to a viewer, or after a skip', () => {
    expect(mountQ({ state: 'finished', lanes: [lane({})] }).find('[data-testid="skip-qa"]').exists()).toBe(false)
    expect(mountQ({ state: 'waiting', lanes: [] }, { dashboard: false }).find('[data-testid="skip-qa"]').exists()).toBe(false)
    expect(mountQ({ state: 'waiting', lanes: [], skipped: true }).find('[data-testid="skip-qa"]').exists()).toBe(false)
  })

  it('keeps Release locked before a skip', () => {
    expect(mountQ({ state: 'waiting', lanes: [] }).find('[data-testid="release"]').exists()).toBe(false)
    const running = mountQ({ state: 'running', lanes: [lane({ state: 'running' })] })
    expect((running.get('[data-testid="release"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('unlocks Release after a skip, says who skipped, and confirms the release in red', async () => {
    for (const qa of [{ state: 'waiting', lanes: [] }, { state: 'running', lanes: [lane({ state: 'running' })] }, { state: 'failure', lanes: [] }] as QAIn[]) {
      document.body.innerHTML = ''
      act.mockClear()
      const w = mountQ({ ...qa, skipped: true, skipped_by: 'a@x.test' })
      expect(w.get('[data-testid="qa-skipped"]').text()).toContain('QA skipped by a@x.test')
      const btn = w.get('[data-testid="release"]')
      expect((btn.element as HTMLButtonElement).disabled).toBe(false)
      await btn.trigger('click')
      const dlg = w.get('[data-testid="release-confirm"]')
      expect(dlg.text()).toContain('Release without QA?')
      expect(dlg.text()).toContain('QA was skipped for this release.')
      await w.get('[data-testid="confirm-ok"]').trigger('click')
      expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', false)
    }
  })

  it('still asks to confirm failed lanes when QA was skipped while it ran', async () => {
    const w = mountQ({ state: 'running', lanes: [lane({ name: 'bad', state: 'failure' }), lane({ name: 'slow', state: 'running' })], skipped: true })
    await w.get('[data-testid="release"]').trigger('click')
    expect(w.get('[data-testid="release-confirm"]').text()).toContain('These QA lanes failed: bad.')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(act).toHaveBeenCalledWith('r1', 'release', 'abc', true)
  })

  it('drops the skipped notice once QA finished after all', () => {
    const w = mountQ({ state: 'finished', lanes: [lane({})], skipped: true })
    expect(w.find('[data-testid="qa-skipped"]').exists()).toBe(false)
  })

  it('re-runs one failed lane after a confirmation', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ name: 'a', state: 'failure' }), lane({ name: 'b', state: 'failure' }), lane({ name: 'c' })] })
    const btns = w.findAll('[data-testid="rerun-lane"]')
    expect(btns).toHaveLength(2)
    await btns[1].trigger('click')
    expect(rerunQa).not.toHaveBeenCalled()
    const dlg = w.get('[data-testid="release-confirm"]')
    expect(dlg.text()).toContain('Re-run this QA lane?')
    expect(dlg.text()).toContain('This runs b again')
    expect(dlg.find('[data-testid="confirm-warning"]').exists()).toBe(false)
    await w.get('[data-testid="confirm-cancel"]').trigger('click')
    expect(rerunQa).not.toHaveBeenCalled()
    await btns[1].trigger('click')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(rerunQa).toHaveBeenCalledWith('r1', 'abc', 'b')
  })

  it('re-runs every failed lane after a confirmation that names them', async () => {
    const w = mountQ({ state: 'finished', lanes: [lane({ name: 'a', state: 'failure' }), lane({ name: 'b', state: 'failure' }), lane({ name: 'c' })] })
    await w.get('[data-testid="rerun-all"]').trigger('click')
    const dlg = w.get('[data-testid="release-confirm"]')
    expect(dlg.text()).toContain('Re-run all failed QA lanes?')
    expect(dlg.text()).toContain('This runs a, b again')
    await w.get('[data-testid="confirm-ok"]').trigger('click')
    expect(rerunQa).toHaveBeenCalledWith('r1', 'abc', '')
  })

  it('offers re-runs only once QA finished with a failed lane, and not to a viewer', () => {
    const none = (w: ReturnType<typeof mountQ>) => !w.find('[data-testid="rerun-lane"]').exists() && !w.find('[data-testid="rerun-all"]').exists()
    expect(none(mountQ({ state: 'running', lanes: [lane({ state: 'failure' }), lane({ name: 'm', state: 'running' })] }))).toBe(true)
    expect(none(mountQ({ state: 'finished', lanes: [lane({})] }))).toBe(true)
    expect(none(mountQ({ state: 'finished', lanes: [lane({ state: 'failure' })] }, { dashboard: false }))).toBe(true)
    const one = mountQ({ state: 'finished', lanes: [lane({ state: 'failure' })] })
    expect(one.findAll('[data-testid="rerun-lane"]')).toHaveLength(1)
    expect(one.find('[data-testid="rerun-all"]').exists()).toBe(true)
  })
})
