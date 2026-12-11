<script setup lang="ts">
import { computed } from 'vue'
import type { RebuildBar } from '../composables/useOverviewData'
import { groupByCategory, groupOverviewProjects } from '../lib/overview'
import { useProducts } from '../composables/useProducts'

const props = defineProps<{
  bars: RebuildBar[]
  windowLabel: string
  accentOf: (project: string) => string
}>()

// Until the product list loads, fall back to the default product so rows show.
const { products, selected } = useProducts()
const productList = computed(() => products.value.length > 0 ? products.value : [selected.value])

// One section per product, then shared and PR rows, each split into Devel / Staging / Releases / PRs; bars stay rebuild-sorted within each.
const groups = computed(() => groupOverviewProjects(props.bars, productList.value)
  .map(s => ({ ...s, categories: groupByCategory(s.rows, b => b.project) })))
</script>

<template>
  <div class="bg-bg-card border border-border rounded-[14px] p-[18px_20px] flex flex-col gap-4">
    <div class="flex items-baseline justify-between">
      <h2 class="m-0 text-[14px] font-bold">Rebuilds by project</h2>
      <span class="text-[12px] text-text-muted">last {{ windowLabel }}</span>
    </div>

    <div v-if="bars.length === 0" class="text-[13px] text-text-muted">
      No rebuilds in this window
    </div>

    <div v-else class="flex flex-col gap-3">
      <template v-for="section in groups" :key="section.key">
        <div data-testid="product-title" class="text-[12px] font-bold text-text-primary mt-1 first:mt-0">{{ section.title }}</div>
        <template v-for="group in section.categories" :key="group.category">
        <!-- Category separator -->
        <div class="flex items-center gap-2 mt-1 first:mt-0">
          <span class="text-[10.5px] font-bold uppercase tracking-[0.06em] text-text-secondary">{{ group.category }}</span>
          <span class="flex-1 border-t border-border" />
        </div>
        <div
          v-for="bar in group.items"
          :key="bar.project"
          class="grid grid-cols-[215px_1fr_54px] items-center gap-3.5"
        >
          <div class="flex items-center gap-2 min-w-0">
            <span class="w-[9px] h-[9px] rounded-[3px] shrink-0" :style="{ background: accentOf(bar.project) }" />
            <span class="font-mono text-[12.5px] font-semibold truncate">{{ bar.project }}</span>
          </div>
          <div
            class="h-[22px] bg-bg-muted rounded-md overflow-hidden"
            role="img"
            :aria-label="`${bar.project} — ${bar.count} rebuilds`"
          >
            <div
              class="h-full rounded-md transition-[width] duration-300"
              :style="{ width: `${bar.pct}%`, background: accentOf(bar.project) }"
            />
          </div>
          <span class="font-mono text-[13px] font-bold text-right">{{ bar.count }}</span>
        </div>
        </template>
      </template>
    </div>
  </div>
</template>
