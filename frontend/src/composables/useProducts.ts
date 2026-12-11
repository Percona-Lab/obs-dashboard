import { computed, ref } from 'vue'
import type { Product } from '../types/api'

// main.ts waits for the list before mounting, so the fetch must not hang.
const LOAD_TIMEOUT_MS = 5000

// Used until the list loads, or when it cannot be fetched, so the board renders.
const FALLBACK_PRODUCT: Product = {
  id: 'ppg', label: 'PPG', unit_label: 'PostgreSQL', tiers: ['devel', 'staging', 'releases'],
}

// Module-level singleton: one product selection per page.
const products = ref<Product[]>([])
const selectedId = ref('') // '' = default (first product)

const selected = computed<Product>(() =>
  products.value.find(p => p.id === selectedId.value) ?? products.value[0] ?? FALLBACK_PRODUCT)
const isDefault = computed(() => selected.value.id === (products.value[0] ?? FALLBACK_PRODUCT).id)

async function load(): Promise<void> {
  try {
    const res = await fetch('/api/products', { signal: AbortSignal.timeout(LOAD_TIMEOUT_MS) })
    if (!res.ok) return
    const body = await res.json() as { products?: Product[] }
    if (Array.isArray(body.products)) products.value = body.products
  } catch {
    // Backend unreachable or too slow: keep the current list.
  }
}

export function useProducts() {
  return { products, selectedId, selected, isDefault, load }
}

export function resetProductsForTests(): void {
  products.value = []
  selectedId.value = ''
}
