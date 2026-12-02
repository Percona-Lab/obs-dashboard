<script setup lang="ts">
import { safeHref } from '../../lib/safeHref'
import { buildNumber, platformNote, sinceText } from '../../lib/qaFormat'
import type { QaFailure } from '../../types/qa'

// 'rows': the overview's one-line rows; 'platform': the major detail's builds with their platform chips.
withDefaults(defineProps<{ failures: QaFailure[]; signedIn: boolean; variant?: 'rows' | 'platform' }>(), { variant: 'rows' })
defineEmits<{ mark: [f: QaFailure]; clear: [markId: number]; openProject: [project: string] }>()

const TAG = 'text-[10.5px] font-bold uppercase tracking-[0.04em] py-[3px] px-[9px] rounded-[6px] whitespace-nowrap'

function job(f: QaFailure): string {
  return f.new ? f.key.pipeline : f.build_title
}

function platforms(f: QaFailure): string {
  return f.failed_platforms.length ? f.failed_platforms.join(', ') : 'platforms unknown'
}

function jenkins(f: QaFailure): string {
  const n = buildNumber(f.build_url)
  return n ? `Jenkins #${n} ↗` : 'Jenkins ↗'
}

function key(f: QaFailure, i: number): string {
  return `${f.major}|${i}|${f.build_url}|${f.project}|${f.key.label}`
}
</script>

<template>
  <div class="flex flex-col">
    <div v-for="(f, i) in failures" :key="key(f, i)" data-testid="failure-row" class="flex flex-wrap items-center gap-x-4 gap-y-1.5 border-t border-t-border first:border-t-0 border-l-4 px-4 py-2.5 text-[12.5px]" :class="f.new ? 'border-l-fail' : 'border-l-warn'">
      <!-- tag: NEW, or KNOWN with its ticket -->
      <span v-if="f.new" data-testid="tag" :class="TAG" class="bg-fail-tint text-fail">{{ variant === 'rows' ? 'NEW · no ticket' : 'NEW' }}</span>
      <template v-else>
        <a v-if="safeHref(f.ticket_url)" data-testid="ticket" :href="safeHref(f.ticket_url)" target="_blank" rel="noopener noreferrer" :title="`Open ${f.ticket}`" :class="TAG" class="bg-warn-tint text-warn no-underline">KNOWN · {{ f.ticket }} ↗</a>
        <span v-else data-testid="ticket" :class="TAG" class="bg-warn-tint text-warn">KNOWN · {{ f.ticket }}</span>
      </template>

      <template v-if="variant === 'rows'">
        <code class="font-mono text-[12.5px] font-semibold text-text-primary">PG {{ f.major }}</code>
        <div class="flex min-w-0 flex-1 flex-col gap-0.5">
          <span class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] font-bold text-text-primary [overflow-wrap:anywhere]">
            {{ f.title }}
            <button v-if="f.project" data-testid="open-project" type="button" title="OBS project" class="cursor-pointer border-none font-mono text-[10.5px] font-semibold py-[2px] px-[7px] rounded-[6px]" :class="f.project.startsWith('ppg:devel:') ? 'bg-warn-tint text-warn' : 'bg-brand-purple-tint text-brand-purple'" @click="$emit('openProject', f.project)">{{ f.project }}</button>
          </span>
          <span data-testid="platforms" class="font-mono text-[11.5px] text-text-muted [overflow-wrap:anywhere]">{{ job(f) }} · {{ platforms(f) }}</span>
        </div>
        <div data-testid="since" class="flex flex-col">
          <span class="text-[10px] font-bold uppercase tracking-[0.05em] text-text-muted">Failing since</span>
          <span class="font-mono text-[11.5px] text-text-secondary">{{ sinceText(f.since, f.since_runs) }}</span>
        </div>
      </template>
      <template v-else>
        <span class="text-[13px] font-bold text-text-primary [overflow-wrap:anywhere]">{{ f.title }}</span>
        <button v-if="f.project" data-testid="open-project" type="button" title="OBS project" class="cursor-pointer border-none font-mono text-[10.5px] font-semibold py-[2px] px-[7px] rounded-[6px]" :class="f.project.startsWith('ppg:devel:') ? 'bg-warn-tint text-warn' : 'bg-brand-purple-tint text-brand-purple'" @click="$emit('openProject', f.project)">{{ f.project }}</button>
        <span data-testid="platforms" class="font-mono text-[11.5px] text-text-muted">{{ job(f) }} · failing since {{ sinceText(f.since, f.since_runs) }}</span>
      </template>

      <a v-if="safeHref(f.build_url)" data-testid="jenkins" :href="safeHref(f.build_url)" target="_blank" rel="noopener noreferrer" class="text-[11.5px] font-bold text-brand-purple no-underline whitespace-nowrap" :class="variant === 'platform' ? 'ml-auto' : ''">{{ jenkins(f) }}</a>
      <template v-if="signedIn">
        <span v-if="f.new && !f.markable" data-testid="mark-later" class="text-[11.5px] text-text-muted" :class="variant === 'platform' && !safeHref(f.build_url) ? 'ml-auto' : ''" title="This run's report has no qa entry names, so this build cannot be told apart from its siblings yet.">Can be marked after the next PG {{ f.major }} nightly</span>
        <button v-else-if="f.new" data-testid="mark-known" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" :class="variant === 'platform' && !safeHref(f.build_url) ? 'ml-auto' : ''" @click="$emit('mark', f)">Mark known</button>
        <button v-else data-testid="clear-mark" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" :class="variant === 'platform' && !safeHref(f.build_url) ? 'ml-auto' : ''" @click="$emit('clear', f.mark_id)">Clear</button>
      </template>

      <template v-if="variant === 'platform'">
        <div v-if="f.failed_platforms.length" class="flex basis-full flex-wrap gap-1.5">
          <span v-for="p in f.failed_platforms" :key="p" data-testid="platform-chip" class="font-mono text-[11px] font-semibold py-[2px] px-[8px] rounded-[6px] bg-fail-tint text-fail">{{ p }} ✕</span>
        </div>
        <span data-testid="platform-note" class="basis-full text-[12.5px] text-text-muted">{{ platformNote(f) }}</span>
      </template>
    </div>
  </div>
</template>
