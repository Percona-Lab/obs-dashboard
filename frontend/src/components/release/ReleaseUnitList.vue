<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { UnitFreeze, UnitRow } from '../../types/release'
import ReleaseSpinner from './ReleaseSpinner.vue'
import { groupUnits } from '../../lib/unitGroups'
import { useProducts } from '../../composables/useProducts'

const props = defineProps<{ units: UnitRow[]; busy: boolean; error: string; freeze: UnitFreeze[] | null }>()
const emit = defineEmits<{ cut: [units: string[]]; open: [releaseId: string]; 'open-builds': [] }>()

const ticked = ref<string[]>([])

const { selected: product } = useProducts()
const groups = computed(() => groupUnits(props.units, product.value.unit_label))

// Drop ticks on units that are no longer tickable, so one that is blocked and
// later tickable again is not silently re-ticked.
const isTickable = (u: string) => props.units.some((r) => r.unit === u && r.tickable)
watch(() => props.units, () => { ticked.value = ticked.value.filter(isTickable) })
const selected = computed(() => ticked.value.filter(isTickable))

function toggle(unit: string, on: boolean) {
  ticked.value = on ? [...ticked.value, unit] : ticked.value.filter((u) => u !== unit)
}

const alertClass: Record<string, string> = {
  not_built: 'border-fail bg-fail-tint',
  in_flight: 'border-warn bg-warn-tint',
  unchanged: 'border-border-strong bg-bg-muted',
}
const pillClass = (u: UnitRow) => {
  if (u.blocked?.reason === 'in_flight') return 'bg-warn-tint text-warn'
  if (u.blocked?.reason === 'unchanged') return 'bg-bg-muted text-text-muted'
  return u.built < u.total ? 'bg-fail-tint text-fail' : 'bg-ok-tint text-ok'
}

const freezeOf = (unit: string) => props.freeze?.find((f) => f.unit === unit)
const freezePill = (unit: string) => {
  const state = freezeOf(unit)?.state
  if (state === 'frozen') return { text: '❄ frozen', cls: 'bg-brand-purple-tint text-brand-purple' }
  if (state === 'partial') return { text: '❄ partly frozen', cls: 'bg-warn-tint text-warn' }
  return null
}

// The warning for a ticked unit that is not fully frozen; null when there is nothing to say.
const NOT_FROZEN_TAIL = 'a dependency update can start rebuilds while this release is prepared.'
const notFrozenText = (unit: string): string | null => {
  const f = freezeOf(unit)
  if (f?.state === 'unfrozen') return `Not frozen: ${NOT_FROZEN_TAIL}`
  if (f?.state === 'partial') {
    const frozen = f.instances.filter((i) => i.state === 'frozen').map((i) => i.instance)
    return frozen.length ? `Frozen on ${frozen.join(', ')} only: ${NOT_FROZEN_TAIL}` : `Not frozen: ${NOT_FROZEN_TAIL}`
  }
  return null
}
</script>

<template>
  <div data-testid="unit-list" class="flex flex-col gap-2">
    <div v-if="error" data-testid="units-error" class="rounded-[10px] border border-fail bg-fail-tint px-3 py-2 text-[13px] text-fail">
      Could not load the release units: {{ error }}
    </div>
    <template v-else>
      <div v-if="!units.length" class="text-[13px] text-text-muted">No release units.</div>
      <section v-for="g in groups" :key="g.key" class="flex flex-col gap-[6px]">
        <h4 data-testid="unit-group" class="m-0 mt-2 text-[11px] font-bold uppercase tracking-[0.06em] text-text-muted">{{ g.title }}</h4>
        <div
          v-for="u in g.rows"
          :key="u.unit"
          :data-unit="u.unit"
          class="grid grid-cols-[26px_1fr_auto] items-center gap-[10px] rounded-[10px] border bg-bg-card px-3 py-[10px]"
          :class="[selected.includes(u.unit) ? 'border-brand-purple' : 'border-border', u.tickable ? '' : 'opacity-70']"
        >
          <input
            type="checkbox"
            class="h-4 w-4"
            :disabled="!u.tickable"
            :checked="selected.includes(u.unit)"
            :aria-label="`Select ${u.unit}`"
            @change="toggle(u.unit, ($event.target as HTMLInputElement).checked)"
          />
          <div class="min-w-0">
            <div class="font-mono text-[13px] text-text-primary">{{ u.unit }}</div>
            <div class="mt-[2px] text-[12px] text-text-muted">
              <span v-if="u.members.length">{{ u.members.join(' · ') }} &nbsp;·&nbsp; </span>last released {{ u.last_release || 'never' }}
            </div>
          </div>
          <div class="flex items-center gap-1">
            <span
              v-if="freezePill(u.unit)"
              data-testid="freeze-pill"
              class="whitespace-nowrap rounded-full px-2 py-[2px] text-[11px]"
              :class="freezePill(u.unit)!.cls"
            >{{ freezePill(u.unit)!.text }}</span>
            <span class="whitespace-nowrap rounded-full px-2 py-[2px] text-[11px]" :class="pillClass(u)">{{ u.built }} / {{ u.total }} built</span>
          </div>
          <div
            v-if="u.blocked"
            class="col-span-2 col-start-2 flex flex-wrap items-center gap-2 rounded-[4px] border-l-[3px] px-[10px] py-[6px] text-[12px] text-text-primary"
            :class="alertClass[u.blocked.reason]"
          >
            <span>{{ u.blocked.text }}<template v-if="u.blocked.reason === 'not_built' && (u.blocked.packages ?? []).length">: <b class="font-mono">{{ (u.blocked.packages ?? []).join(', ') }}</b></template></span>
            <button
              v-if="u.blocked.reason === 'in_flight' && u.blocked.release_id"
              data-testid="open-release"
              type="button"
              class="cursor-pointer border-0 bg-transparent p-0 text-[12px] font-semibold text-brand-purple underline"
              @click="emit('open', u.blocked.release_id!)"
            >Continue that release</button>
            <button
              v-if="u.blocked.reason === 'not_built'"
              data-testid="open-builds"
              type="button"
              class="cursor-pointer border-0 bg-transparent p-0 text-[12px] font-semibold text-brand-purple underline"
              @click="emit('open-builds')"
            >Open in Builds</button>
          </div>
          <div
            v-if="selected.includes(u.unit) && notFrozenText(u.unit)"
            data-testid="not-frozen"
            class="col-span-2 col-start-2 flex flex-wrap items-center gap-2 rounded-[4px] border-l-[3px] border-warn bg-warn-tint px-[10px] py-[6px] text-[12px] text-text-primary"
          >{{ notFrozenText(u.unit) }}</div>
        </div>
      </section>
      <div v-if="units.length" class="mt-3 flex items-center justify-between gap-3 border-t border-border pt-3 text-[13px] text-text-muted">
        <span>{{ selected.length }} unit{{ selected.length === 1 ? '' : 's' }} selected<template v-if="selected.length > 1"> · they go out together in one release</template></span>
        <button
          data-testid="cut-release"
          type="button"
          class="cursor-pointer rounded-[8px] border border-border-strong bg-bg-card px-4 py-2 text-[13px] font-semibold text-brand-purple disabled:cursor-default disabled:opacity-50"
          :disabled="!selected.length || busy"
          :aria-busy="busy ? 'true' : undefined"
          @click="emit('cut', [...selected])"
        ><ReleaseSpinner v-if="busy" light class="mr-[6px]" />Cut release</button>
      </div>
    </template>
  </div>
</template>
