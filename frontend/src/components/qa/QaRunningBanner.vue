<script setup lang="ts">
import { computed, ref } from 'vue'
import { safeHref } from '../../lib/safeHref'
import { fmtAge, runName } from '../../lib/qaFormat'
import type { QaActiveRun } from '../../types/qa'

const props = defineProps<{ run: QaActiveRun }>()
const open = ref(false)

const name = computed(() => runName(props.run.majors, props.run.rerun))
const age = computed(() => fmtAge(props.run.since, Date.now()))
const pct = computed(() => (props.run.total ? Math.min(100, Math.round((props.run.done * 100) / props.run.total)) : 0))

function jobState(j: { status: string; conclusion: string }): string {
  return j.status === 'completed' ? (j.conclusion || 'completed') : j.status
}
</script>

<template>
  <div data-testid="running-banner" class="rounded-[12px] border border-border border-l-4 border-l-info bg-bg-card px-4 py-3 text-[13px]">
    <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5">
      <span class="text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px] bg-info-tint text-info">Running now</span>
      <span data-testid="run-name" class="font-semibold text-text-primary">{{ name }}</span>
      <div data-testid="progress" role="img" :aria-label="`${run.done} of ${run.total} builds done`" class="h-2 min-w-[120px] flex-1 overflow-hidden rounded-full bg-bg-card-2">
        <div class="h-2 rounded-full bg-info" :style="{ width: `${pct}%` }" />
      </div>
      <span class="font-mono text-[12.5px] text-text-primary">{{ run.done }} / {{ run.total }} done</span>
      <span data-testid="failing-so-far" class="text-[12.5px] font-semibold" :class="run.failing > 0 ? 'text-fail' : 'text-ok'">{{ run.failing }} failing so far</span>
      <span class="text-[12.5px] text-text-muted">
        <a v-if="safeHref(run.url)" :href="safeHref(run.url)" target="_blank" rel="noopener noreferrer" class="font-bold text-brand-purple no-underline">started {{ age }} ago ↗</a>
        <template v-else>started {{ age }} ago</template>
      </span>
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
