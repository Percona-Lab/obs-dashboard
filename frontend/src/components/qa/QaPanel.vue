<script setup lang="ts">
import { useQa } from '../../composables/useQa'

const { data } = useQa()
</script>

<template>
  <section data-testid="qa-panel" class="flex flex-col gap-4">
    <h2 class="m-0 text-[17px] font-bold text-text-primary">Nightly QA</h2>
    <div
      v-for="w in data?.warnings ?? []"
      :key="w"
      role="alert"
      class="px-4 py-2 rounded-[10px] border border-border bg-warn-tint text-warn text-[13px]"
    >{{ w }}</div>
  </section>
</template>
