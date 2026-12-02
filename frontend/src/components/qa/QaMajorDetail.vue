<script setup lang="ts">
import { computed } from 'vue'
import { safeHref } from '../../lib/safeHref'
import { fmtDay, fmtDuration, weekdayFor } from '../../lib/qaFormat'
import QaHeader from './QaHeader.vue'
import QaFailingList from './QaFailingList.vue'
import QaRuntimeChart from './QaRuntimeChart.vue'
import type { QaFailure, QaMajorDetail, QaMajorRow, QaScheduleDay } from '../../types/qa'

const props = defineProps<{ detail: QaMajorDetail; row: QaMajorRow; signedIn: boolean; schedule?: QaScheduleDay[]; refreshedAt?: string | null }>()
defineEmits<{ back: []; mark: [f: QaFailure]; clear: [markId: number]; openProject: [project: string] }>()

const subtitle = computed(() => {
  const projects = props.detail.projects.length ? props.detail.projects : [`ppg:staging:${props.detail.major}`]
  const day = weekdayFor(props.schedule ?? [], props.detail.major)
  return `${projects.join(' + ')}${day ? ` · nightly on ${day}` : ''}`
})

const known = computed(() => Math.max(0, props.detail.failing - props.detail.new))
const failingNote = computed(() => {
  const d = props.detail
  let s = `${d.new} new`
  if (d.known_tickets.length) s += ` · ${known.value} known (${d.known_tickets.join(', ')})`
  else if (known.value > 0) s += ` · ${known.value} known`
  if (d.not_run.length) s += ` · ${d.not_run.length} not run`
  return s
})
const hhmm = (iso: string | null) => (iso ? iso.slice(11, 16) : '–')
const runWindow = computed(() => `${hhmm(props.detail.last_run_at)} → ${hhmm(props.detail.last_run_end_at)} UTC · ${props.detail.last_run_manual ? 'manual' : 'nightly'}`)

const CARD = 'flex flex-col gap-1 rounded-[12px] border border-border bg-bg-card px-4 py-3'
const LABEL = 'text-[10px] font-bold uppercase tracking-[0.05em] text-text-muted'
const BIG = 'font-mono text-[26px] font-extrabold leading-none tabular-nums'
const NOTE = 'text-[12.5px] text-text-muted'
</script>

<template>
  <div data-testid="major-detail" class="flex flex-col gap-4">
    <button data-testid="back" type="button" class="self-start cursor-pointer rounded-[8px] border border-border bg-bg-card px-2.5 py-1 text-[12px] text-text-primary" @click="$emit('back')">← All majors</button>
    <QaHeader :title="`PG ${detail.major}`" :subtitle="subtitle" :refreshed-at="refreshedAt ?? null" />

    <div class="grid grid-cols-1 min-[560px]:grid-cols-2 min-[1000px]:grid-cols-4 gap-3.5">
      <div data-testid="card-failing" :class="CARD">
        <span :class="LABEL">Failing (last run)</span>
        <span data-testid="failing-value" :class="[BIG, detail.failing > 0 ? 'text-fail' : 'text-ok']">{{ detail.failing }} / {{ detail.total }}</span>
        <span :class="NOTE">{{ failingNote }}</span>
      </div>
      <div data-testid="card-last-run" :class="CARD">
        <span :class="LABEL">Last run</span>
        <span class="font-mono text-[18px] font-semibold text-text-primary">
          <a v-if="safeHref(row.last_run_url)" :href="safeHref(row.last_run_url)" target="_blank" rel="noopener noreferrer" class="text-brand-purple no-underline">{{ fmtDay(detail.last_run_at) }}</a>
          <template v-else>{{ fmtDay(detail.last_run_at) }}</template>
        </span>
        <span :class="NOTE">{{ runWindow }}</span>
      </div>
      <div data-testid="card-runtime" :class="CARD">
        <span :class="LABEL">Run time</span>
        <span :class="[BIG, 'text-text-primary']">{{ fmtDuration(detail.runtime_s) }}</span>
        <span v-if="detail.slow" class="text-[12.5px] font-semibold text-warn">+{{ detail.slow_pct }}% vs median {{ fmtDuration(detail.median_s) }}</span>
        <span v-else :class="NOTE">median {{ fmtDuration(detail.median_s) }}</span>
      </div>
      <div data-testid="card-slowest" :class="CARD">
        <span :class="LABEL">Slowest build</span>
        <template v-if="detail.slowest">
          <span class="font-mono text-[14px] font-semibold text-text-primary [overflow-wrap:anywhere]">{{ detail.slowest.name }}</span>
          <span :class="NOTE">{{ fmtDuration(detail.slowest.duration_s) }}<template v-if="detail.slowest.usual_s !== null"> · usually {{ fmtDuration(detail.slowest.usual_s) }}</template></span>
        </template>
        <span v-else :class="NOTE">Not available (Jenkins)</span>
      </div>
    </div>

    <section class="rounded-[12px] border border-border bg-bg-card overflow-hidden" aria-labelledby="qa-rt-title">
      <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-5 py-3 border-b border-border">
        <h3 id="qa-rt-title" class="m-0 text-[15px] font-bold text-text-primary">Run time, last 5 runs</h3>
        <span class="text-[12.5px] text-text-muted">From the run's start to its last build finishing · dashed line: median</span>
      </div>
      <div class="px-5 py-4"><QaRuntimeChart :runtimes="detail.runtimes" :median="detail.median_s" /></div>
    </section>

    <section class="rounded-[12px] border border-border bg-bg-card overflow-hidden" aria-labelledby="qa-pf-title">
      <div class="px-5 py-3 border-b border-border"><h3 id="qa-pf-title" class="m-0 text-[15px] font-bold text-text-primary">Failing builds, by platform</h3></div>
      <p v-if="!detail.failing_builds.length" data-testid="no-failing" class="m-0 px-5 py-4 text-[13px] text-text-muted">Nothing failing in the last run.</p>
      <QaFailingList v-else variant="platform" :failures="detail.failing_builds" :signed-in="signedIn" @mark="$emit('mark', $event)" @clear="$emit('clear', $event)" @open-project="$emit('openProject', $event)" />
    </section>

    <section v-if="detail.not_run.length" class="rounded-[12px] border border-border bg-bg-card overflow-hidden" aria-labelledby="qa-nr-title">
      <div class="px-5 py-3 border-b border-border"><h3 id="qa-nr-title" class="m-0 text-[15px] font-bold text-text-primary">Not run ({{ detail.not_run.length }})</h3></div>
      <p class="m-0 px-5 py-3 text-[12.5px] text-text-muted">Builds of the last run that Jenkins never ran. Their GitHub jobs passed, so GitHub doesn't show them as failing.</p>
      <div v-for="(b, i) in detail.not_run" :key="i" data-testid="not-run-row" class="flex flex-col gap-1 border-t border-t-border border-l-4 border-l-blocked px-4 py-2.5 text-[12.5px]">
        <div class="flex flex-wrap items-center justify-between gap-x-4">
          <span class="text-[13px] font-bold text-text-primary">{{ b.label ? `${b.pipeline} · ${b.label}` : b.pipeline }}</span>
          <a v-if="safeHref(b.job_url)" :href="safeHref(b.job_url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">GitHub job ↗</a>
        </div>
        <span class="font-mono text-[11.5px] text-text-muted [overflow-wrap:anywhere]">{{ b.error || 'No result recorded' }}</span>
      </div>
    </section>
  </div>
</template>
