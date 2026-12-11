<script setup lang="ts">
import type { Product } from '../types/api'

// Scopes the tabs to one product. A lone product has nothing to switch to
// and shows as plain text.
defineProps<{
  products: Product[]
  selectedId: string
}>()

const emit = defineEmits<{
  select: [id: string]
}>()
</script>

<template>
  <select
    v-if="products.length > 1"
    data-testid="product-switcher"
    aria-label="Product"
    class="product-control cursor-pointer"
    :value="selectedId"
    @change="emit('select', ($event.target as HTMLSelectElement).value)"
  >
    <option v-for="p in products" :key="p.id" :value="p.id">{{ p.label }}</option>
  </select>
  <span v-else-if="products.length === 1" data-testid="product-switcher" class="product-control">{{ products[0].label }}</span>
</template>

<style scoped>
.product-control {
  @apply shrink-0 inline-flex items-center px-[12px] py-2 rounded-[10px] border border-border bg-bg-card text-text-secondary text-[13px] font-semibold;
  font-family: inherit;
}
</style>
