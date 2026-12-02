<script setup lang="ts">
import { fmtAgo } from '../../lib/qaFormat'

defineProps<{ title: string; subtitle: string; refreshedAt: string | null }>()
</script>

<template>
  <div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
    <div class="min-w-0">
      <h2 data-testid="qa-title" class="m-0 text-[15px] font-bold text-text-primary">{{ title }}</h2>
      <p v-if="subtitle" data-testid="qa-subtitle" class="m-0 mt-1 text-[12.5px] text-text-muted">{{ subtitle }}</p>
    </div>
    <div class="flex flex-col items-end gap-0.5">
      <span data-testid="qa-updated" class="font-mono text-[10.5px] text-text-secondary">{{ refreshedAt ? `updated ${fmtAgo(refreshedAt, Date.now())}` : 'not refreshed yet' }}</span>
      <span class="text-[12px] text-text-muted">Refreshes every 10 min</span>
    </div>
  </div>
</template>
