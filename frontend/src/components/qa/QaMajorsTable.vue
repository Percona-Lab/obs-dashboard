<script setup lang="ts">
import { safeHref } from '../../lib/safeHref'
import { fmtDay, fmtDuration, KIND_MARK, KIND_SQUARE, KIND_TEXT, runLabel, STATUS_PILL } from '../../lib/qaFormat'
import type { QaMajorRow } from '../../types/qa'

defineProps<{ majors: QaMajorRow[] }>()
defineEmits<{ select: [major: string] }>()

// A literal class so Tailwind generates it; shared by the header and every row.
const COLS = 'sm:grid-cols-[64px_minmax(0,1.5fr)_64px_minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1.1fr)_72px]'
const TAG = 'text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px] whitespace-nowrap'
const SQUARE = 'inline-grid h-[22px] w-[22px] place-items-center rounded-[6px] border text-[11px] font-bold leading-none no-underline'
const SWATCH = 'inline-block h-[12px] w-[12px] rounded-[4px] border'

function pillText(m: QaMajorRow): string {
  switch (m.status) {
    case 'pass': return '✓ All passing'
    case 'fail': return `${m.failing} failing`
    case 'known': return `${m.failing} failing · all known`
    case 'running': return `Running · ${m.jobs_done} / ${m.jobs_total}`
    case 'queued': return 'Queued'
    default: return 'No runs yet'
  }
}
</script>

<template>
  <section class="rounded-[12px] border border-border bg-bg-card overflow-hidden" aria-labelledby="qa-majors-title">
    <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-5 py-3 border-b border-border">
      <h3 id="qa-majors-title" class="m-0 text-[15px] font-bold text-text-primary">Majors</h3>
      <span class="text-[12.5px] text-text-muted">Last 5 runs: newest → oldest (nightly and manual)</span>
    </div>
    <div class="hidden sm:grid gap-3 items-center p-[9px_20px] bg-bg-card-2 border-b border-border text-[10.5px] font-bold uppercase tracking-[0.05em] text-text-muted" :class="COLS">
      <span>Major</span><span>Status</span><span>Failing</span><span>Last run</span><span>Run time</span><span>Last 5 runs</span><span />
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

      <span class="flex flex-wrap items-center gap-1.5">
        <span data-testid="status-pill" :class="[TAG, STATUS_PILL[m.status]]">{{ pillText(m) }}</span>
        <span v-if="m.status === 'fail' && m.new > 0" data-testid="new-tag" :class="TAG" class="bg-fail text-white">{{ m.new }} new</span>
        <button v-if="m.not_run > 0" data-testid="not-run-tag" type="button" :title="`Builds that did not run, or QA jobs that left no report: see why on the PG ${m.major} page`" :class="TAG" class="cursor-pointer border-none bg-blocked-tint text-blocked" @click.stop="$emit('select', m.major)">◌ {{ m.not_run }} not run</button>
      </span>

      <span data-testid="failing" class="font-mono text-[12px] tabular-nums text-text-primary">{{ m.runs.length ? `${m.failing} / ${m.total}` : '–' }}</span>

      <span class="flex flex-col gap-0.5 font-mono text-[12px] text-text-secondary">
        <span>
          <a v-if="safeHref(m.last_run_url)" data-testid="last-run" :href="safeHref(m.last_run_url)" target="_blank" rel="noopener noreferrer" class="font-semibold text-brand-purple no-underline" @click.stop>{{ fmtDay(m.last_run_at) }}</a>
          <span v-else data-testid="last-run">{{ fmtDay(m.last_run_at) }}</span>
        </span>
        <span v-if="m.latest_night" data-testid="latest-night" class="text-[11px] text-text-muted">
          <a v-if="safeHref(m.latest_night.url)" :href="safeHref(m.latest_night.url)" target="_blank" rel="noopener noreferrer" class="no-underline text-text-muted" @click.stop>{{ fmtDay(m.latest_night.started_at) }}: {{ KIND_TEXT[m.latest_night.kind] }}</a>
          <template v-else>{{ fmtDay(m.latest_night.started_at) }}: {{ KIND_TEXT[m.latest_night.kind] }}</template>
        </span>
      </span>

      <span class="flex flex-col gap-0.5 font-mono text-[12px] tabular-nums text-text-secondary">
        <span data-testid="runtime">{{ fmtDuration(m.runtime_s) }}</span>
        <span v-if="m.slow" data-testid="runtime-note" class="text-[11px] font-semibold text-warn">+{{ m.slow_pct }}% vs median {{ fmtDuration(m.median_s) }}</span>
        <span v-else-if="m.median_s !== null" data-testid="runtime-note" class="text-[11px] text-text-muted">median {{ fmtDuration(m.median_s) }}</span>
      </span>

      <span class="flex items-center gap-1.5">
        <template v-for="(r, i) in m.runs" :key="i">
          <a
            v-if="safeHref(r.url)"
            data-testid="run-square"
            :href="safeHref(r.url)"
            target="_blank"
            rel="noopener noreferrer"
            :title="runLabel(r)"
            :aria-label="runLabel(r)"
            :class="[SQUARE, KIND_SQUARE[r.kind]]"
            @click.stop
          >{{ KIND_MARK[r.kind] }}</a>
          <span v-else data-testid="run-square" :title="runLabel(r)" :aria-label="runLabel(r)" :class="[SQUARE, KIND_SQUARE[r.kind]]">{{ KIND_MARK[r.kind] }}</span>
        </template>
      </span>

      <span class="text-right">
        <button v-if="m.runs.length" data-testid="details-link" type="button" class="[background:none] border-none p-0 cursor-pointer text-[11.5px] font-bold text-brand-purple whitespace-nowrap" @click.stop="$emit('select', m.major)">Details →</button>
      </span>
    </div>

    <div data-testid="legend" class="flex flex-wrap items-center gap-x-4 gap-y-1.5 px-5 py-3 border-t border-border text-[11.5px] text-text-muted">
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.pass]" />All passing</span>
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.known]" />Known failures only (ticket open)</span>
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.fail]" />New failures</span>
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.running]" />Running</span>
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.queued]" />Queued</span>
      <span class="inline-flex items-center gap-1.5"><i :class="[SWATCH, KIND_SQUARE.skipped]" />Skipped (nothing changed)</span>
      <span>Run time flagged when ≥ 50% slower than the median of the major's last 5 runs</span>
    </div>
  </section>
</template>
