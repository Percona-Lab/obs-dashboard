<script setup lang="ts">
import { safeHref } from '../../lib/safeHref'
import { fmtDay, fmtDuration, STATUS_PILL, KIND_DOT } from '../../lib/qaFormat'
import type { QaMajorRow } from '../../types/qa'

defineProps<{ majors: QaMajorRow[] }>()
defineEmits<{ select: [major: string] }>()

// A literal class so Tailwind generates it; shared by the header and every row.
const COLS = 'sm:grid-cols-[70px_90px_minmax(0,1.2fr)_100px_minmax(0,1fr)_minmax(0,1.2fr)]'
</script>

<template>
  <div class="rounded-[12px] border border-border bg-bg-card overflow-hidden">
    <div class="hidden sm:grid gap-3 items-center p-[9px_20px] bg-bg-card-2 border-b border-border text-[10.5px] font-bold uppercase tracking-[0.05em] text-text-muted" :class="COLS">
      <span>Major</span><span>Status</span><span>Failing</span><span>Last run</span><span>Run time</span><span>Last 5 runs</span>
    </div>
    <div
      v-for="m in majors"
      :key="m.major"
      :data-testid="`major-row-${m.major}`"
      class="grid grid-cols-2 gap-3 items-center p-[10px_20px] border-b border-border last:border-b-0 cursor-pointer hover:bg-bg-card-2 text-[13px]"
      :class="COLS"
      @click="$emit('select', m.major)"
    >
      <button type="button" class="[background:none] border-none p-0 text-left cursor-pointer font-mono text-[13.5px] font-semibold text-text-primary">PG {{ m.major }}</button>
      <span><span data-testid="status-pill" class="text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px]" :class="STATUS_PILL[m.status]">{{ m.status }}</span></span>
      <span data-testid="failing" class="font-mono text-[12px] tabular-nums text-text-primary">
        <template v-if="m.status === 'none'">–</template>
        <template v-else-if="m.status === 'running'">{{ m.jobs_done }} / {{ m.jobs_total }} jobs</template>
        <template v-else>{{ m.failing }} / {{ m.total }}<span v-if="m.new > 0" class="text-fail"> ({{ m.new }} new)</span></template>
      </span>
      <span class="font-mono text-[12px] text-text-secondary">
        <a v-if="safeHref(m.last_run_url)" :href="safeHref(m.last_run_url)" target="_blank" rel="noopener noreferrer" class="font-semibold text-brand-purple no-underline" @click.stop>{{ fmtDay(m.last_run_at) }}</a>
        <template v-else>{{ fmtDay(m.last_run_at) }}</template>
      </span>
      <span class="font-mono text-[12px] tabular-nums text-text-secondary">
        <span data-testid="runtime">{{ fmtDuration(m.runtime_s) }}</span>
        <span v-if="m.slow" class="ml-1 text-warn font-semibold">+{{ m.slow_pct }}% slow</span>
      </span>
      <span class="flex items-center gap-1.5">
        <template v-for="(r, i) in m.runs" :key="i">
          <a
            v-if="safeHref(r.url)"
            data-testid="run-dot"
            :href="safeHref(r.url)"
            target="_blank"
            rel="noopener noreferrer"
            :title="`${fmtDay(r.started_at)}: ${r.kind}${r.manual ? ' (manual)' : ''}`"
            class="inline-block h-3 w-3 rounded-full"
            :class="KIND_DOT[r.kind]"
            @click.stop
          />
          <span
            v-else
            data-testid="run-dot"
            :title="`${fmtDay(r.started_at)}: ${r.kind}${r.manual ? ' (manual)' : ''}`"
            class="inline-block h-3 w-3 rounded-full"
            :class="KIND_DOT[r.kind]"
          />
        </template>
      </span>
    </div>
  </div>
</template>
