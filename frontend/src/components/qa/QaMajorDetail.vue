<script setup lang="ts">
import { computed } from 'vue'
import { safeHref } from '../../lib/safeHref'
import { fmtDay, fmtDuration, STATUS_PILL } from '../../lib/qaFormat'
import StatCard from '../StatCard.vue'
import QaFailingList from './QaFailingList.vue'
import type { QaFailure, QaMajorDetail, QaMajorRow } from '../../types/qa'

const props = defineProps<{ detail: QaMajorDetail; row: QaMajorRow; signedIn: boolean }>()
defineEmits<{ back: []; mark: [f: QaFailure]; clear: [markId: number]; openProject: [project: string] }>()

const maxRuntime = computed(() => Math.max(1, ...props.detail.runtimes.map((r) => r.seconds)))
const hhmm = (iso: string | null) => (iso ? iso.slice(11, 16) : '–')
const VALUE = 'text-[26px] font-extrabold leading-none tabular-nums text-text-primary'
</script>

<template>
  <div data-testid="major-detail" class="flex flex-col gap-4">
    <div class="flex items-center gap-3">
      <button data-testid="back" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card px-2.5 py-1 text-[12px] text-text-primary" @click="$emit('back')">← Back</button>
      <h2 class="m-0 font-mono text-[15px] font-semibold text-text-primary">PG {{ detail.major }}</h2>
      <span class="text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px]" :class="STATUS_PILL[row.status]">{{ row.status }}</span>
      <span v-if="detail.known_tickets.length" class="text-[12px] text-text-secondary">Known: {{ detail.known_tickets.join(', ') }}</span>
    </div>

    <div class="grid grid-cols-1 min-[760px]:grid-cols-3 gap-3.5">
      <StatCard label="Last run" tint="info">
        <template #value><div :class="VALUE">{{ fmtDay(detail.last_run_at) }}</div></template>
        <template #footnote>
          {{ hhmm(detail.last_run_at) }}–{{ hhmm(detail.last_run_end_at) }} UTC<span v-if="detail.last_run_manual"> · manual</span>
          <a v-if="safeHref(row.last_run_url)" :href="safeHref(row.last_run_url)" target="_blank" rel="noopener noreferrer" class="ml-1 font-bold text-brand-purple no-underline">GitHub run ↗</a>
        </template>
      </StatCard>
      <StatCard label="Failing" tint="crit">
        <template #value><div :class="VALUE">{{ detail.failing }} / {{ detail.total }}</div></template>
        <template #footnote>{{ detail.new }} new · {{ detail.failing - detail.new }} known · {{ detail.not_run.length }} did not run</template>
      </StatCard>
      <StatCard label="Run time" tint="brand">
        <template #value><div :class="VALUE">{{ fmtDuration(detail.runtime_s) }}</div></template>
        <template #footnote>
          median {{ fmtDuration(detail.median_s) }}<span v-if="detail.slow" class="ml-1 font-semibold text-warn">+{{ detail.slow_pct }}% slow</span>
        </template>
      </StatCard>
    </div>

    <section v-if="detail.runtimes.length" class="flex flex-col gap-2">
      <h3 class="m-0 text-[15px] font-bold text-text-primary">Run times</h3>
      <div class="flex flex-col gap-1.5 rounded-[12px] border border-border bg-bg-card p-4">
        <div v-for="(r, i) in detail.runtimes" :key="i" data-testid="runtime-row" class="grid grid-cols-[90px_minmax(0,1fr)_70px_50px] items-center gap-3 text-[12px]">
          <span class="font-mono text-[11px] text-text-secondary">{{ fmtDay(r.started_at) }}<span v-if="r.manual" class="text-text-muted"> (manual)</span></span>
          <span class="h-2 rounded-full bg-bg-card-2"><span class="block h-2 rounded-full" :class="r.slow ? 'bg-warn' : 'bg-info'" :style="{ width: `${Math.round((r.seconds / maxRuntime) * 100)}%` }" /></span>
          <span class="font-mono tabular-nums text-text-primary">{{ fmtDuration(r.seconds) }}</span>
          <span class="text-[10.5px] font-bold uppercase tracking-[0.04em] text-warn">{{ r.slow ? 'slow' : '' }}</span>
        </div>
      </div>
    </section>

    <section v-if="detail.slowest" data-testid="slowest" class="text-[12.5px] text-text-muted">
      Slowest build: <span class="font-mono font-semibold text-text-primary">{{ detail.slowest.name }}</span>
      · {{ fmtDuration(detail.slowest.duration_s) }}<template v-if="detail.slowest.usual_s !== null"> (usually {{ fmtDuration(detail.slowest.usual_s) }})</template>
    </section>

    <section v-if="detail.failing_builds.length" class="flex flex-col gap-2">
      <h3 class="m-0 text-[15px] font-bold text-text-primary">Failing builds</h3>
      <QaFailingList :failures="detail.failing_builds" :signed-in="signedIn" @mark="$emit('mark', $event)" @clear="$emit('clear', $event)" @open-project="$emit('openProject', $event)" />
    </section>

    <section v-if="detail.not_run.length" class="flex flex-col gap-2">
      <h3 class="m-0 text-[15px] font-bold text-text-primary">Did not run</h3>
      <div class="flex flex-col rounded-[12px] border border-border bg-bg-card overflow-hidden">
        <div v-for="(b, i) in detail.not_run" :key="i" data-testid="not-run-row" class="flex flex-wrap items-center gap-x-4 border-t border-t-border first:border-t-0 border-l-4 border-l-blocked px-4 py-2.5 text-[12.5px]">
          <span class="font-mono text-[13px] font-semibold text-text-primary">{{ b.pipeline }}</span>
          <span class="font-mono text-[11px] text-text-muted">{{ b.label }}</span>
          <span class="min-w-0 flex-1 text-text-secondary">{{ b.error || 'No result recorded' }}</span>
          <a v-if="safeHref(b.job_url)" :href="safeHref(b.job_url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">Job ↗</a>
        </div>
      </div>
    </section>
  </div>
</template>
