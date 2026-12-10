<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRelease } from '../../composables/useRelease'
import { safeHref } from '../../lib/safeHref'
import ReleaseSpinner from './ReleaseSpinner.vue'
import ReleaseConfirm from './ReleaseConfirm.vue'
import ReleaseRemovals from './ReleaseRemovals.vue'
import type { Lane, QAKind, QAKindName, QAKindState, ReleaseState } from '../../types/release'

const props = defineProps<{ release: ReleaseState }>()
const { act, rerunQa, busy, pending } = useRelease()

const qa = computed(() => props.release.qa)
const lanes = computed(() => qa.value?.lanes ?? [])
const failed = computed(() => lanes.value.filter((l) => l.state === 'failure'))
// Lanes that are neither passed nor failed while QA is finished should not happen; treat them like failures.
const unfinished = computed(() => qa.value?.state === 'finished' ? lanes.value.filter((l) => l.state !== 'success' && l.state !== 'failure') : [])
const passed = computed(() => lanes.value.filter((l) => l.state === 'success'))
const running = computed(() => lanes.value.filter((l) => l.state === 'queued' || l.state === 'running'))
const canAct = computed(() => props.release.dashboard)
const skipped = computed(() => !!qa.value?.skipped)
// Release needs QA to have finished, or a user to have skipped it.
const releasable = computed(() => qa.value?.state === 'finished' || skipped.value)
const canRelease = computed(() => canAct.value && releasable.value && !busy.value)
const KIND_ORDER: QAKindName[] = ['packages', 'tarballs', 'containers']
const KIND_LABEL: Record<QAKindName, string> = { packages: 'Packages', tarballs: 'Tarballs', containers: 'Containers' }
const STATE_WORD: Record<QAKindState, string> = { not_started: 'not started', starting: 'starting', running: 'running', finished: 'finished', nothing: 'nothing to test', failure: 'failed to start' }
// A payload without kinds (older backend) is treated as having none.
const kinds = computed<QAKind[]>(() => [...(qa.value?.kinds ?? [])].sort((a, b) => KIND_ORDER.indexOf(a.kind) - KIND_ORDER.indexOf(b.kind)))
const startedKinds = computed(() => kinds.value.filter((k) => k.state !== 'not_started'))
const notStartedKinds = computed(() => kinds.value.filter((k) => k.state === 'not_started'))
const kindFinished = (kind: QAKindName) => kinds.value.some((k) => k.kind === kind && k.state === 'finished')
const anyKindFailed = computed(() => kinds.value.some((k) => k.state === 'failure'))
// 'a', 'a and b', 'a, b and c'
const joinList = (items: string[]) => items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
const capitalise = (t: string) => t.charAt(0).toUpperCase() + t.slice(1)
const partialText = computed(() => startedKinds.value.length && notStartedKinds.value.length
  ? `Only the ${joinList(startedKinds.value.map((k) => k.kind))} QA tests were run. ${capitalise(joinList(notStartedKinds.value.map((k) => k.kind)))} in this release were not tested.`
  : '')
// Kinds the user left unticked; every kind starts ticked.
const unticked = ref<Partial<Record<QAKindName, boolean>>>({})
const selected = computed(() => notStartedKinds.value.filter((k) => !unticked.value[k.kind]).map((k) => k.kind))
const allNotStarted = computed(() => kinds.value.length > 0 && !startedKinds.value.length)
const canSkip = computed(() => canAct.value && !!qa.value && !releasable.value)

interface Group { key: string; unit: string; title: string; failed: Lane[]; passed: Lane[]; other: Lane[] }
function groupsOf(kind: QAKindName): Group[] {
  const titleOf = (unit: string) => props.release.units.find((u) => u.unit === unit)?.release_id || unit
  const map = new Map<string, Group>()
  for (const l of lanes.value.filter((l) => l.kind === kind)) {
    const key = l.unit
    let g = map.get(`${kind}/${key}`)
    if (!g) { g = { key: `${kind}/${key}`, unit: key, title: key ? titleOf(key) : 'Other', failed: [], passed: [], other: [] }; map.set(`${kind}/${key}`, g) }
    if (l.state === 'failure') g.failed.push(l)
    else if (l.state === 'success') g.passed.push(l)
    else g.other.push(l)
  }
  const all = [...map.values()]
  // The "Other" group goes last.
  return [...all.filter((g) => g.unit), ...all.filter((g) => !g.unit)]
}
const sections = computed(() => startedKinds.value.map((k) => ({ ...k, groups: groupsOf(k.kind) })))
const showPassed = ref<Record<string, boolean>>({})

function link(l: Lane): { text: string; href: string | undefined } {
  return l.jenkins_url
    ? { text: 'Jenkins job ↗', href: safeHref(l.jenkins_url) }
    : { text: 'GitHub job ↗', href: safeHref(l.url) }
}

// Pins the release id, head and failed-lane state the user saw when the dialog opened.
const dialog = ref<{ id: string; head: string; confirmFailed: boolean } | null>(null)
const hasBad = computed(() => failed.value.length > 0 || unfinished.value.length > 0)
const openRelease = () => { dialog.value = { id: props.release.id, head: props.release.head_sha, confirmFailed: hasBad.value } }
const releaseBody = computed(() => {
  const parts: string[] = []
  if (qa.value?.state !== 'finished') parts.push('QA was skipped for this release.')
  else if (!lanes.value.length) parts.push('No QA tests ran for this release.')
  if (partialText.value) parts.push(partialText.value)
  if (failed.value.length) parts.push(`These QA lanes failed: ${failed.value.map((l) => l.name).join(', ')}.`)
  if (unfinished.value.length) parts.push(`These QA lanes did not finish: ${unfinished.value.map((l) => l.name).join(', ')}.`)
  parts.push(parts.length ? 'The release merges the PR and cannot be undone.' : 'This merges the release PR and cannot be undone.')
  return parts.join(' ')
})
async function doRelease() {
  const d = dialog.value
  dialog.value = null
  // QA may have gone back to running while the dialog was open.
  if (d && releasable.value) await act(d.id, 'release', d.head, d.confirmFailed)
}
const approve = () => act(props.release.id, 'approve-qa', props.release.head_sha, false, selected.value)
const retryQa = () => act(props.release.id, 'retry-qa', props.release.head_sha)
const qaFailed = computed(() => qa.value?.state === 'failure')
// Without QA: the release was skipped and QA has not finished since.
const withoutQa = computed(() => qa.value?.state !== 'finished')
// Pins the release id and head the user saw when the dialog opened.
const skipDialog = ref<{ id: string; head: string } | null>(null)
// GitHub runs a job again only once the run of the lane's own kind has completed.
const canRerunLane = (l: Lane) => canAct.value && kindFinished(l.kind)
const rerunnable = computed(() => failed.value.filter(canRerunLane))
const canRerun = computed(() => rerunnable.value.length > 0)
// Pins the release id, head and lanes the user saw when the dialog opened. lane is '' for every failed lane.
const rerunDialog = ref<{ id: string; head: string; lane: string; names: string[] } | null>(null)
const openRerun = (lane: string) => {
  rerunDialog.value = { id: props.release.id, head: props.release.head_sha, lane, names: lane ? [lane] : rerunnable.value.map((l) => l.name) }
}
// The lane whose re-run is in flight; '' for all of them, null for none.
const rerunning = ref<string | null>(null)
async function doRerun() {
  const d = rerunDialog.value
  rerunDialog.value = null
  if (!d) return
  rerunning.value = d.lane
  try { await rerunQa(d.id, d.head, d.lane) } finally { rerunning.value = null }
}
async function doSkip() {
  const d = skipDialog.value
  skipDialog.value = null
  if (d) await act(d.id, 'skip-qa', d.head)
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div v-if="skipped && withoutQa" data-testid="qa-skipped" role="status" class="rounded-[10px] border border-fail p-3 text-fail">
      <b>QA skipped{{ qa?.skipped_by ? ` by ${qa.skipped_by}` : '' }}.</b> This version of the release PR can be released without QA.
    </div>

    <div v-if="partialText" data-testid="qa-partial" role="status" class="rounded-[10px] border border-warn p-3 text-warn">{{ partialText }}</div>

    <template v-if="qa?.state === 'waiting' || !qa">
      <ReleaseRemovals :release="release" />
    </template>

    <template v-else>
      <div v-if="qaFailed && !anyKindFailed" data-testid="qa-error" class="rounded-[10px] border border-fail p-3 text-fail"><b>{{ qa.error || 'QA could not start.' }}</b></div>

      <div v-if="qa.state === 'running' && !lanes.length" data-testid="qa-starting" role="status" class="flex items-center gap-2 rounded-[10px] border border-border p-3 text-text-secondary"><ReleaseSpinner /><span>Waiting for QA to start</span></div>
      <div v-else-if="qa.state === 'finished' && !lanes.length" data-testid="qa-none" class="rounded-[10px] border border-border p-3 text-text-secondary">No QA tests are defined for this release, so nothing ran. You can release it.</div>
      <div v-else-if="!qaFailed || lanes.length" data-testid="qa-counts" class="flex gap-4 text-[13px]">
        <span class="text-ok">{{ passed.length }} passed</span>
        <span class="text-fail">{{ failed.length }} failed</span>
        <span class="text-warn">{{ running.length }} running</span>
      </div>

      <section v-for="k in sections" :key="k.kind" data-testid="qa-kind-section" class="flex flex-col gap-2">
        <div class="flex flex-wrap items-center gap-3">
          <b class="text-text-primary">{{ KIND_LABEL[k.kind] }} · {{ STATE_WORD[k.state] }}</b>
          <a v-if="safeHref(k.url)" :href="safeHref(k.url)" target="_blank" rel="noopener noreferrer" class="text-[12px] text-brand-purple">View the run on GitHub</a>
        </div>
        <div v-if="k.state === 'failure'" data-testid="qa-failed" class="rounded-[10px] border border-fail p-3 font-semibold text-fail">{{ k.error || 'QA could not start.' }}</div>
        <div v-for="g in k.groups" :key="g.key" data-testid="qa-group" class="rounded-[10px] border border-border p-3">
          <div data-testid="qa-group-title" class="mb-2 font-mono text-[12px] font-bold text-text-primary">{{ g.title }}</div>
          <div v-for="l in g.failed" :key="l.name" data-testid="lane-failed" class="flex items-center gap-3 py-1 text-[13px]">
            <span class="text-fail">✗</span><span class="font-mono">{{ l.name }}</span>
            <a v-if="link(l).href" :href="link(l).href" target="_blank" rel="noopener noreferrer" class="ml-auto text-[12px] text-brand-purple">{{ link(l).text }}</a>
            <button v-if="canRerunLane(l)" type="button" data-testid="rerun-lane" :disabled="busy" :aria-label="`Re-run ${l.name}`" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-border bg-transparent px-2 py-[2px] text-[12px] text-text-primary disabled:opacity-50" :class="link(l).href ? '' : 'ml-auto'" @click="openRerun(l.name)" :aria-busy="rerunning === l.name ? 'true' : undefined"><ReleaseSpinner v-if="rerunning === l.name" />Re-run</button>
          </div>
          <div v-for="l in g.other" :key="l.name" data-testid="lane-running" class="flex items-center gap-3 py-1 text-[13px] text-text-secondary">
            <ReleaseSpinner v-if="l.state === 'queued' || l.state === 'running'" /><span v-else class="text-warn">◐</span><span class="font-mono">{{ l.name }}</span>
          </div>
          <template v-if="g.passed.length">
            <button type="button" data-testid="toggle-passed" class="cursor-pointer border-0 bg-transparent p-0 text-[12px] text-brand-purple" @click="showPassed[g.key] = !showPassed[g.key]">{{ g.passed.length }} passed {{ g.passed.length === 1 ? 'lane' : 'lanes' }} · {{ showPassed[g.key] ? 'hide' : 'show' }}</button>
            <div v-if="showPassed[g.key]">
              <div v-for="l in g.passed" :key="l.name" data-testid="lane-passed" class="flex items-center gap-3 py-1 text-[13px] text-text-secondary">
                <span class="text-ok">✓</span><span class="font-mono">{{ l.name }}</span>
                <a v-if="link(l).href" :href="link(l).href" target="_blank" rel="noopener noreferrer" class="ml-auto text-[12px] text-brand-purple">{{ link(l).text }}</a>
              </div>
            </div>
          </template>
        </div>
      </section>

      <div v-if="canAct && anyKindFailed" class="flex flex-wrap items-center gap-3">
        <button type="button" data-testid="retry-qa" :disabled="busy" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-border bg-transparent px-3 py-[6px] text-text-primary disabled:opacity-50" @click="retryQa" :aria-busy="pending === 'retry-qa' ? 'true' : undefined"><ReleaseSpinner v-if="pending === 'retry-qa'" />Retry QA</button>
        <small class="text-text-muted">Or use "Update to latest main &amp; restart" above.</small>
      </div>

      <ReleaseRemovals :release="release" />

      <div v-if="canRerun" class="flex items-center gap-3">
        <button type="button" data-testid="rerun-all" :disabled="busy" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-border bg-transparent px-3 py-[6px] text-text-primary disabled:opacity-50" @click="openRerun('')" :aria-busy="rerunning === '' ? 'true' : undefined"><ReleaseSpinner v-if="rerunning === ''" />Re-run all failed</button>
        <small class="text-text-muted">Runs the failed lanes again on the same QA run. Passed lanes keep their result.</small>
      </div>
      <p v-if="failed.length" class="m-0 text-[12px] text-text-muted">Re-run a failed lane, or fix the failures outside the dashboard and use "Update to latest main &amp; restart" above, or release anyway after a confirmation.</p>
    </template>

    <div v-if="qa && canAct && notStartedKinds.length" class="flex flex-col gap-2">
      <div data-testid="qa-kinds" role="group" aria-labelledby="qa-kinds-label" class="flex flex-wrap items-center gap-4">
        <span id="qa-kinds-label" class="font-semibold text-text-primary">Run QA for:</span>
        <label v-for="k in kinds" :key="k.kind" class="inline-flex items-center gap-2">
          <input type="checkbox" :data-testid="`qa-kind-${k.kind}`" :checked="k.state !== 'not_started' || !unticked[k.kind]" :disabled="k.state !== 'not_started'" @change="unticked[k.kind] = !($event.target as HTMLInputElement).checked">
          {{ KIND_LABEL[k.kind] }}
        </label>
      </div>
      <div class="flex items-center gap-3">
        <button type="button" data-testid="approve-qa" :disabled="busy || !selected.length" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-brand-purple bg-brand-purple px-3 py-[6px] font-semibold text-white disabled:opacity-50" @click="approve" :aria-busy="pending === 'approve-qa' ? 'true' : undefined"><ReleaseSpinner v-if="pending === 'approve-qa'" light />{{ allNotStarted ? 'Approve & run QA' : 'Run selected' }}</button>
        <small class="text-text-muted">Adds one qa-release-&lt;kind&gt; label per ticked kind to the PR.</small>
      </div>
    </div>

    <template v-if="qa && (qa.state !== 'waiting' || skipped)">
      <div v-if="canAct" class="flex items-center gap-3">
        <button type="button" data-testid="release" :disabled="!canRelease" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-brand-purple bg-brand-purple px-3 py-[6px] font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50" @click="openRelease" :aria-busy="pending === 'release' ? 'true' : undefined"><ReleaseSpinner v-if="pending === 'release'" light />Release</button>
        <small v-if="!releasable && qaFailed" class="text-text-muted">Not available: QA did not run.</small>
        <small v-else-if="!releasable" class="text-text-muted">Available once every QA lane has finished.</small>
      </div>
    </template>

    <div v-if="canSkip" class="flex items-center gap-3">
      <button type="button" data-testid="skip-qa" :disabled="busy" class="inline-flex items-center gap-2 cursor-pointer rounded-md border border-fail bg-transparent px-3 py-[6px] text-fail disabled:opacity-50" @click="skipDialog = { id: release.id, head: release.head_sha }" :aria-busy="pending === 'skip-qa' ? 'true' : undefined"><ReleaseSpinner v-if="pending === 'skip-qa'" />Skip QA</button>
      <small class="text-text-muted">Makes "Release" available without QA. Asks for confirmation.</small>
    </div>

    <ReleaseConfirm v-if="dialog" :title="withoutQa ? 'Release without QA?' : hasBad ? 'Release with failed lanes?' : 'Release now?'" :body="releaseBody" :confirm-label="withoutQa ? 'Release without QA' : hasBad ? 'Release anyway' : 'Release'" :danger="hasBad || withoutQa" @confirm="doRelease" @cancel="dialog = null" />
    <ReleaseConfirm v-if="rerunDialog" :title="rerunDialog.lane ? 'Re-run this QA lane?' : 'Re-run all failed QA lanes?'" :body="`This runs ${rerunDialog.names.join(', ')} again on the same QA run. Release is not available until QA has finished again.`" confirm-label="Re-run" @confirm="doRerun" @cancel="rerunDialog = null" />
    <ReleaseConfirm v-if="skipDialog" title="Skip QA?" warning="The packages of this version of the release PR will not be tested." body="Skip QA only when it already passed on an earlier iteration of this release PR. After this, Release is available without QA, and a comment on the PR says that QA was skipped. Updating to latest main asks for QA again." confirm-label="Skip QA" danger @confirm="doSkip" @cancel="skipDialog = null" />
  </div>
</template>
