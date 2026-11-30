<script setup lang="ts">
import { computed, ref } from 'vue'
import { safeHref } from '../../lib/safeHref'
import { fmtAge } from '../../lib/qaFormat'
import type { QaActiveRun } from '../../types/qa'

const props = defineProps<{ run: QaActiveRun }>()
const open = ref(false)

const majors = computed(() => props.run.majors.map((m) => `PG ${m}`).join(', '))
const age = computed(() => fmtAge(props.run.since, Date.now()))

function jobState(j: { status: string; conclusion: string }): string {
  return j.status === 'completed' ? (j.conclusion || 'completed') : j.status
}
</script>

<template>
  <div data-testid="running-banner" class="rounded-[12px] border border-info bg-info-tint px-4 py-3 text-[13px]">
    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <span class="text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px] bg-bg-card text-info">{{ run.queued ? 'Queued' : 'Running now' }}</span>
      <span class="font-mono text-[12.5px] font-semibold text-text-primary">{{ majors }} · {{ run.done }} / {{ run.total }} jobs · {{ run.failing }} failing</span>
      <span class="font-mono text-[10.5px] text-text-muted">{{ run.queued ? 'queued' : 'running' }} for {{ age }}</span>
      <span v-if="run.rerun" class="text-text-muted">re-run</span>
      <a v-if="safeHref(run.url)" :href="safeHref(run.url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">GitHub run ↗</a>
      <button data-testid="toggle-jobs" type="button" class="ml-auto [background:none] border-none cursor-pointer text-text-secondary" :aria-expanded="open" @click="open = !open">{{ open ? '▾' : '▸' }} jobs</button>
    </div>
    <ul v-if="open" class="m-0 mt-2 flex list-none flex-col gap-1 p-0">
      <li v-for="j in run.jobs" :key="j.name" data-testid="job-row" class="flex flex-wrap items-center gap-x-3 text-[12px]">
        <span class="font-mono text-[11px] font-semibold text-text-primary">{{ j.name }}</span>
        <span class="font-mono text-[10.5px] text-text-muted">{{ jobState(j) }}</span>
        <a v-if="safeHref(j.url)" :href="safeHref(j.url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">GitHub ↗</a>
        <a v-if="safeHref(j.jenkins_url)" :href="safeHref(j.jenkins_url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">Jenkins ↗</a>
      </li>
    </ul>
  </div>
</template>
