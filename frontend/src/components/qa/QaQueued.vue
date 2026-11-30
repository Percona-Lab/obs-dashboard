<script setup lang="ts">
import { safeHref } from '../../lib/safeHref'
import { fmtAge, runName } from '../../lib/qaFormat'
import type { QaActiveRun } from '../../types/qa'

// The runs waiting to start; `running` says whether another nightly is in progress.
defineProps<{ runs: QaActiveRun[]; running: boolean }>()
</script>

<template>
  <div data-testid="queued-block" class="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-[12px] border border-border border-l-4 border-l-info bg-bg-card px-4 py-3 text-[13px]">
    <span class="text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px] bg-info-tint text-info">Queued</span>
    <span v-for="(r, i) in runs" :key="`${r.url}|${i}`" data-testid="queued-run" class="text-text-primary">
      <a v-if="safeHref(r.url)" :href="safeHref(r.url)" target="_blank" rel="noopener noreferrer" class="font-bold text-brand-purple no-underline">{{ runName(r.majors, r.rerun) }}</a>
      <template v-else>{{ runName(r.majors, r.rerun) }}</template>
      <span class="text-text-muted"> · waiting {{ fmtAge(r.since, Date.now()) }}</span>
    </span>
    <span data-testid="queued-note" class="text-[12.5px] text-text-muted">{{ running
      ? 'Nightlies run one at a time: these start when the running one ends.'
      : "Nothing is running, so GitHub hasn't started these yet: usually no runner is free. Open a run to see why." }}</span>
  </div>
</template>
