<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQa } from '../../composables/useQa'
import { useAuth } from '../../composables/useAuth'
import { safeHref } from '../../lib/safeHref'
import { fmtAgo } from '../../lib/qaFormat'
import type { QaFailure, QaMarkRequest } from '../../types/qa'
import QaRunningBanner from './QaRunningBanner.vue'
import QaMajorsTable from './QaMajorsTable.vue'
import QaFailingList from './QaFailingList.vue'
import QaMajorDetail from './QaMajorDetail.vue'
import QaKnownDialog from './QaKnownDialog.vue'

const props = defineProps<{ major: string }>()
const emit = defineEmits<{ 'update:major': [major: string]; openBuilds: [project: string] }>()

const { data, error, mark, clear } = useQa()
const { signedIn } = useAuth()

const schedule = computed(() => {
  const s = data.value?.schedule ?? []
  if (s.length === 0) return ''
  const label = (d: { day: string; major: string }) => `${d.day[0].toUpperCase()}${d.day.slice(1)} PG ${d.major}`
  return s.length === 1 ? label(s[0]) : `${label(s[0])} → ${label(s[s.length - 1])}`
})

const detail = computed(() => (props.major ? data.value?.details[props.major] : undefined))
const detailRow = computed(() => data.value?.majors.find((m) => m.major === props.major))

// The mark dialog: one failure at a time; the error is the server's text for the last attempt.
const target = ref<QaFailure | null>(null)
const markError = ref('')

function openMark(f: QaFailure) { markError.value = ''; target.value = f }

async function submitMark(req: QaMarkRequest) {
  markError.value = ''
  try {
    await mark(req)
    target.value = null
  } catch (e) {
    markError.value = e instanceof Error ? e.message : String(e)
  }
}

async function clearMark(id: number) {
  try {
    await clear(id)
  } catch (e) {
    markError.value = e instanceof Error ? e.message : String(e)
  }
}
</script>

<template>
  <section data-testid="qa-panel" class="flex flex-col gap-4">
    <div v-if="data" class="flex flex-wrap items-baseline justify-between gap-2">
      <h2 class="m-0 text-[15px] font-bold text-text-primary">Nightly QA <span class="ml-2 text-[12.5px] font-normal text-text-muted">{{ schedule }}</span></h2>
      <span class="font-mono text-[10.5px] text-text-muted">{{ data.refreshed_at ? `refreshed ${fmtAgo(data.refreshed_at, Date.now())}` : 'not refreshed yet' }}</span>
    </div>
    <h2 v-else class="m-0 text-[15px] font-bold text-text-primary">Nightly QA</h2>
    <div v-if="error" data-testid="qa-load-error" role="alert" class="px-4 py-2 rounded-[10px] border border-border bg-warn-tint text-warn text-[13px]">Could not load QA data: {{ error }}.{{ data ? ' Showing the last data loaded.' : '' }}</div>
    <div
      v-for="w in data?.warnings ?? []"
      :key="w"
      role="alert"
      class="px-4 py-2 rounded-[10px] border border-border bg-warn-tint text-warn text-[13px]"
    >{{ w }}</div>
    <div v-if="markError && !target" role="alert" class="px-4 py-2 rounded-[10px] border border-border bg-fail-tint text-fail text-[13px]">{{ markError }}</div>

    <template v-if="data">
      <QaMajorDetail
        v-if="detail && detailRow"
        :detail="detail"
        :row="detailRow"
        :signed-in="signedIn"
        @back="emit('update:major', '')"
        @mark="openMark"
        @clear="clearMark"
        @open-project="emit('openBuilds', $event)"
      />
      <template v-else>
        <QaRunningBanner v-for="(r, i) in data.active" :key="`${r.url}|${i}`" :run="r" />
        <QaMajorsTable :majors="data.majors" @select="emit('update:major', $event)" />
        <section v-if="data.failures.length" class="flex flex-col gap-2">
          <h3 class="m-0 text-[15px] font-bold text-text-primary">Failing now</h3>
          <QaFailingList :failures="data.failures" :signed-in="signedIn" @mark="openMark" @clear="clearMark" @open-project="emit('openBuilds', $event)" />
        </section>
        <section v-if="data.passing_marks.length" class="flex flex-col gap-2">
          <h3 class="m-0 text-[15px] font-bold text-text-primary">Known, passing now</h3>
          <div class="flex flex-col rounded-[12px] border border-border bg-bg-card overflow-hidden">
            <div v-for="m in data.passing_marks" :key="m.mark_id" data-testid="passing-mark" class="flex flex-wrap items-center gap-x-4 border-t border-t-border first:border-t-0 border-l-4 border-l-ok px-4 py-2.5 text-[12.5px]">
              <a v-if="safeHref(m.ticket_url)" :href="safeHref(m.ticket_url)" target="_blank" rel="noopener noreferrer" class="font-bold text-brand-purple no-underline">{{ m.ticket }}</a>
              <span v-else class="font-semibold text-text-primary">{{ m.ticket }}</span>
              <span class="min-w-0 flex-1 font-mono text-[13px] font-semibold text-text-primary [overflow-wrap:anywhere]">{{ m.title || m.build_title }}</span>
              <span class="font-mono text-[10.5px] text-text-muted">passing for {{ m.passing_runs }} {{ m.passing_runs === 1 ? 'run' : 'runs' }}</span>
              <button v-if="signedIn" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1 text-[12px] text-text-primary" @click="clearMark(m.mark_id)">Clear</button>
            </div>
          </div>
        </section>
      </template>
    </template>

    <QaKnownDialog v-if="target" :failure="target" :error="markError" @submit="submitMark" @cancel="target = null; markError = ''" />
  </section>
</template>
