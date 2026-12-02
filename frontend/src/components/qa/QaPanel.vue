<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQa } from '../../composables/useQa'
import { useAuth } from '../../composables/useAuth'
import { safeHref } from '../../lib/safeHref'
import { majorRange, projectFamilies, scheduleText } from '../../lib/qaFormat'
import type { QaFailure, QaMarkRequest } from '../../types/qa'
import QaHeader from './QaHeader.vue'
import QaQueued from './QaQueued.vue'
import QaRunningBanner from './QaRunningBanner.vue'
import QaMajorsTable from './QaMajorsTable.vue'
import QaFailingList from './QaFailingList.vue'
import QaMajorDetail from './QaMajorDetail.vue'
import QaKnownDialog from './QaKnownDialog.vue'

const props = defineProps<{ major: string }>()
const emit = defineEmits<{ 'update:major': [major: string]; openBuilds: [project: string] }>()

const { data, error, mark, clear } = useQa()
const { signedIn } = useAuth()

const subtitle = computed(() => {
  const d = data.value
  if (!d) return ''
  const sched = scheduleText(d.schedule)
  const range = majorRange(d.majors.length ? d.majors.map((m) => m.major) : d.schedule.map((s) => s.major))
  return `OBS ${projectFamilies(Object.values(d.details).map((x) => x.projects))}${range ? ` · ${range}` : ''} · one major per night${sched ? ` (${sched})` : ''}`
})

const running = computed(() => (data.value?.active ?? []).filter((r) => !r.queued))
const queued = computed(() => (data.value?.active ?? []).filter((r) => r.queued))

type Filter = 'all' | 'new' | 'known'
const filter = ref<Filter>('all')
const failures = computed(() => data.value?.failures ?? [])
const nNew = computed(() => failures.value.filter((f) => f.new).length)
const shown = computed(() => failures.value.filter((f) => filter.value === 'all' || (filter.value === 'new') === f.new))
const filters = computed<{ id: Filter; text: string }[]>(() => [
  { id: 'all', text: `All · ${failures.value.length}` },
  { id: 'new', text: `New · ${nNew.value}` },
  { id: 'known', text: `Known · ${failures.value.length - nNew.value}` },
])

const detail = computed(() => (props.major ? data.value?.details[props.major] : undefined))
const detailRow = computed(() => data.value?.majors.find((m) => m.major === props.major))

// The mark dialog: one failure at a time; the error is the server's text for the last attempt.
const target = ref<QaFailure | null>(null)
const markError = ref('')

function openMark(f: QaFailure) { markError.value = ''; target.value = f }

async function submitMark(req: QaMarkRequest) {
  markError.value = ''
  try {
    await mark(req)
    target.value = null
  } catch (e) {
    markError.value = e instanceof Error ? e.message : String(e)
  }
}

async function clearMark(id: number) {
  try {
    await clear(id)
  } catch (e) {
    markError.value = e instanceof Error ? e.message : String(e)
  }
}
</script>

<template>
  <section data-testid="qa-panel" class="flex flex-col gap-4">
    <QaHeader v-if="data && !(detail && detailRow)" title="Nightly QA" :subtitle="subtitle" :refreshed-at="data.refreshed_at" />
    <h2 v-else-if="!data" class="m-0 text-[15px] font-bold text-text-primary">Nightly QA</h2>
    <div v-if="error" data-testid="qa-load-error" role="alert" class="px-4 py-2 rounded-[10px] border border-border bg-warn-tint text-warn text-[13px]">Could not load QA data: {{ error }}.{{ data ? ' Showing the last data loaded.' : '' }}</div>
    <div
      v-for="w in data?.warnings ?? []"
      :key="w"
      role="alert"
      class="px-4 py-2 rounded-[10px] border border-border bg-warn-tint text-warn text-[13px]"
    >{{ w }}</div>
    <div v-if="markError && !target" role="alert" class="px-4 py-2 rounded-[10px] border border-border bg-fail-tint text-fail text-[13px]">{{ markError }}</div>

    <template v-if="data">
      <QaMajorDetail
        v-if="detail && detailRow"
        :detail="detail"
        :row="detailRow"
        :signed-in="signedIn"
        :schedule="data.schedule"
        :refreshed-at="data.refreshed_at"
        @back="emit('update:major', '')"
        @mark="openMark"
        @clear="clearMark"
        @open-project="emit('openBuilds', $event)"
      />
      <template v-else>
        <QaRunningBanner v-for="(r, i) in running" :key="`${r.url}|${i}`" :run="r" />
        <QaQueued v-if="queued.length" :runs="queued" :running="running.length > 0" />
        <QaMajorsTable :majors="data.majors" @select="emit('update:major', $event)" />
        <section class="rounded-[12px] border border-border bg-bg-card overflow-hidden" aria-labelledby="qa-failing-title">
          <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-5 py-3 border-b border-border">
            <h3 id="qa-failing-title" class="m-0 text-[15px] font-bold text-text-primary">Failing now</h3>
            <div role="group" aria-label="Filter failures" class="flex gap-1.5">
              <button
                v-for="f in filters"
                :key="f.id"
                :data-testid="`filter-${f.id}`"
                type="button"
                :aria-pressed="filter === f.id"
                class="cursor-pointer rounded-[8px] border px-2.5 py-1 text-[12px] font-semibold"
                :class="filter === f.id ? 'border-brand-purple bg-brand-purple-tint text-brand-purple' : 'border-border bg-bg-card-2 text-text-secondary'"
                @click="filter = f.id"
              >{{ f.text }}</button>
            </div>
          </div>
          <p v-if="!shown.length" data-testid="failing-empty" class="m-0 px-5 py-4 text-[13px] text-text-muted">{{ failures.length ? 'Nothing in this filter.' : 'Nothing failing.' }}</p>
          <QaFailingList v-else :failures="shown" :signed-in="signedIn" @mark="openMark" @clear="clearMark" @open-project="emit('openBuilds', $event)" />
        </section>
        <section v-if="data.passing_marks.length" class="flex flex-col gap-2">
          <h3 class="m-0 text-[15px] font-bold text-text-primary">Known, passing now</h3>
          <div class="flex flex-col rounded-[12px] border border-border bg-bg-card overflow-hidden">
            <div v-for="m in data.passing_marks" :key="m.mark_id" data-testid="passing-mark" class="flex flex-wrap items-center gap-x-4 border-t border-t-border first:border-t-0 border-l-4 border-l-ok px-4 py-2.5 text-[12.5px]">
              <a v-if="safeHref(m.ticket_url)" :href="safeHref(m.ticket_url)" target="_blank" rel="noopener noreferrer" class="font-bold text-brand-purple no-underline">{{ m.ticket }}</a>
              <span v-else class="font-semibold text-text-primary">{{ m.ticket }}</span>
              <span class="min-w-0 flex-1 font-mono text-[13px] font-semibold text-text-primary [overflow-wrap:anywhere]">{{ m.title || m.build_title }}</span>
              <span class="font-mono text-[10.5px] text-text-muted">passing for {{ m.passing_runs }} {{ m.passing_runs === 1 ? 'run' : 'runs' }}</span>
              <button v-if="signedIn" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" @click="clearMark(m.mark_id)">Clear</button>
            </div>
          </div>
        </section>
        <section v-if="data.unseen_marks.length" class="flex flex-col gap-2">
          <h3 class="m-0 text-[15px] font-bold text-text-primary">Known, not seen in recent runs</h3>
          <p class="m-0 text-[12px] text-text-muted">These marks match no build of the latest runs. This usually means the QA entry was renamed or removed in obs-packaging: if so, clear the mark, and mark the failure again if it is still there.</p>
          <div class="flex flex-col rounded-[12px] border border-border bg-bg-card overflow-hidden">
            <div v-for="m in data.unseen_marks" :key="m.mark_id" data-testid="unseen-mark" class="flex flex-wrap items-center gap-x-4 border-t border-t-border first:border-t-0 border-l-4 border-l-border px-4 py-2.5 text-[12.5px]">
              <a v-if="safeHref(m.ticket_url)" :href="safeHref(m.ticket_url)" target="_blank" rel="noopener noreferrer" class="font-bold text-brand-purple no-underline">{{ m.ticket }}</a>
              <span v-else class="font-semibold text-text-primary">{{ m.ticket }}</span>
              <span class="min-w-0 flex-1 font-mono text-[13px] font-semibold text-text-primary [overflow-wrap:anywhere]">{{ m.title || m.build_title }}</span>
              <span class="font-mono text-[10.5px] text-text-muted">{{ m.build_title }}{{ m.all_majors ? ' · all majors' : '' }}</span>
              <button v-if="signedIn" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" @click="clearMark(m.mark_id)">Clear</button>
            </div>
          </div>
        </section>
        <footer class="flex flex-wrap gap-x-6 gap-y-1 text-[12px] text-text-muted">
          <span>Data: GitHub Actions (OBS Nightly QA runs) + Jenkins</span>
          <span>Known failures are marked here by signed-in users</span>
        </footer>
      </template>
    </template>

    <QaKnownDialog v-if="target" :failure="target" :error="markError" @submit="submitMark" @cancel="target = null; markError = ''" />
  </section>
</template>
