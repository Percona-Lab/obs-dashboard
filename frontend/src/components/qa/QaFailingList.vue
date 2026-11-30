<script setup lang="ts">
import { safeHref } from '../../lib/safeHref'
import { fmtShort } from '../../lib/qaFormat'
import type { QaFailure } from '../../types/qa'

defineProps<{ failures: QaFailure[]; signedIn: boolean }>()
defineEmits<{ mark: [f: QaFailure]; clear: [markId: number]; openProject: [project: string] }>()

function platforms(f: QaFailure): string {
  switch (f.platform_state) {
    case 'known': return `${f.failed_platforms.length} of ${f.platform_count} platforms: ${f.failed_platforms.join(', ')}`
    case 'outside': return 'Failed outside the platform stages'
    case 'missing': return 'Build no longer kept in Jenkins'
    default: return 'Platforms unknown'
  }
}

function since(f: QaFailure): string {
  return `${fmtShort(f.since)} · ${f.since_runs} ${f.since_runs === 1 ? 'run' : 'runs'}`
}
</script>

<template>
  <div class="flex flex-col rounded-[12px] border border-border bg-bg-card overflow-hidden">
    <div v-for="(f, i) in failures" :key="`${f.major}|${i}|${f.build_url}|${f.project}|${f.key.label}`" data-testid="failure-row" class="flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-t-border first:border-t-0 border-l-4 px-4 py-2.5 text-[12.5px]" :class="f.new ? 'border-l-fail' : 'border-l-warn'">
      <span class="w-[66px] text-center text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px]" :class="f.new ? 'bg-fail-tint text-fail' : 'bg-warn-tint text-warn'">{{ f.new ? 'NEW' : 'KNOWN' }}</span>
      <code class="font-mono text-[12.5px] font-semibold text-text-primary">PG {{ f.major }}</code>
      <button data-testid="open-project" type="button" class="[background:none] border-none p-0 cursor-pointer font-mono text-[11px] font-semibold text-brand-purple" @click="$emit('openProject', f.project)">{{ f.project }}</button>
      <span class="min-w-0 flex-1 font-mono text-[13px] font-semibold text-text-primary [overflow-wrap:anywhere]">
        <template v-if="!f.new">
          <a v-if="safeHref(f.ticket_url)" data-testid="ticket" :href="safeHref(f.ticket_url)" target="_blank" rel="noopener noreferrer" class="mr-1 font-bold text-brand-purple no-underline">{{ f.ticket }}</a>
          <span v-else data-testid="ticket" class="mr-1 font-semibold">{{ f.ticket }}</span>
        </template>
        {{ f.title || f.build_title }}
      </span>
      <span data-testid="platforms" class="text-text-secondary">{{ platforms(f) }}</span>
      <span class="font-mono text-[10.5px] text-text-muted whitespace-nowrap">since {{ since(f) }}</span>
      <a v-if="safeHref(f.build_url)" :href="safeHref(f.build_url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap">Build ↗</a>
      <template v-if="signedIn">
        <button v-if="f.new" data-testid="mark-known" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" @click="$emit('mark', f)">Mark known</button>
        <button v-else data-testid="clear-mark" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" @click="$emit('clear', f.mark_id)">Clear</button>
      </template>
    </div>
  </div>
</template>
