<script setup lang="ts">
import { computed } from 'vue'
import { fmtDay, fmtDuration } from '../../lib/qaFormat'
import type { QaRuntime } from '../../types/qa'

const props = defineProps<{ runtimes: QaRuntime[]; median: number | null }>()

const PLOT = 200 // px of plot height that the tallest value (longest run or median) fills
const max = computed(() => Math.max(1, ...props.runtimes.map((r) => r.seconds), props.median ?? 0))
const px = (s: number) => Math.round((s / max.value) * PLOT)
const dateLabel = (r: QaRuntime) => `${fmtDay(r.started_at)}${r.manual ? ' (manual)' : ''}`
const label = computed(() => `Run times: ${props.runtimes.map((r) => `${dateLabel(r)} ${fmtDuration(r.seconds)}${r.slow ? ' (slow)' : ''}`).join(', ')}${props.median ? `; median ${fmtDuration(props.median)}` : ''}`)
</script>

<template>
  <div data-testid="runtime-chart" role="img" :aria-label="label" class="flex flex-col gap-1.5">
    <div class="relative h-[224px]">
      <div v-if="median" data-testid="median-line" aria-hidden="true" class="absolute inset-x-0 border-t-2 border-dashed border-text-muted" :style="{ bottom: `${px(median)}px` }" />
      <div class="flex h-full items-end">
        <div v-for="(r, i) in runtimes" :key="i" class="flex flex-1 flex-col items-center justify-end gap-1">
          <span class="font-mono text-[11px] font-semibold tabular-nums text-text-primary">{{ fmtDuration(r.seconds) }}</span>
          <div data-testid="runtime-col" :data-slow="r.slow" class="w-10 rounded-t-[4px]" :class="r.slow ? 'bg-fail' : 'bg-info'" :style="{ height: `${px(r.seconds)}px` }" />
        </div>
      </div>
    </div>
    <div class="flex">
      <span v-for="(r, i) in runtimes" :key="i" class="flex-1 text-center font-mono text-[11px] text-text-secondary">{{ dateLabel(r) }}</span>
    </div>
  </div>
</template>
