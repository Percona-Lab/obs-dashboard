<script setup lang="ts">
import { ref } from 'vue'
import { useAuth } from '../composables/useAuth'
import { useProducts } from '../composables/useProducts'
import { useSettingsProducts } from '../composables/useSettingsProducts'
import type { Product } from '../types/api'

const { user } = useAuth()
const { products } = useProducts()
const { add, update, remove, move } = useSettingsProducts()

const newId = ref('')
const newLabel = ref('')
const newUnit = ref('')
const addError = ref<string | null>(null)
const rowError = ref<string | null>(null)
const busy = ref(false)

const editingId = ref<string | null>(null)
const editLabel = ref('')
const editUnit = ref('')
const editError = ref<string | null>(null)

const btn = 'text-[12px] font-semibold px-[10px] py-[4px] rounded-[8px] border border-border bg-bg-card text-text-secondary cursor-pointer disabled:opacity-40 disabled:cursor-default'
const field = 'px-3 py-2 rounded-[10px] border border-border bg-bg-app text-[13px] text-text-primary'

async function onAdd() {
  busy.value = true
  addError.value = await add({ id: newId.value.trim(), label: newLabel.value.trim(), unit_label: newUnit.value.trim() })
  busy.value = false
  if (addError.value === null) newId.value = newLabel.value = newUnit.value = ''
}

function onEdit(p: Product) {
  editingId.value = p.id
  editLabel.value = p.label
  editUnit.value = p.unit_label
  editError.value = null
}

async function onSave(id: string) {
  busy.value = true
  editError.value = await update(id, editLabel.value.trim(), editUnit.value.trim())
  busy.value = false
  if (editError.value === null) editingId.value = null
}

async function onRemove(p: Product) {
  if (!window.confirm(`Remove ${p.label}? Its builds and artifacts are hidden, not deleted.`)) return
  rowError.value = await remove(p.id)
}

async function onMove(id: string, direction: 'up' | 'down') {
  rowError.value = await move(id, direction)
}
</script>

<template>
  <section data-testid="products-zone" class="rounded-[14px] border border-border bg-bg-card p-5 flex flex-col gap-4">
    <header class="flex flex-col gap-1">
      <h2 class="m-0 text-[16px] font-bold text-text-primary">Products</h2>
      <p class="m-0 text-[12.5px] text-text-muted">
        The products the dashboard shows. The first one is the default.
      </p>
    </header>

    <ul class="m-0 p-0 list-none flex flex-col divide-y divide-border border border-border rounded-[10px]">
      <li v-for="(p, i) in products" :key="p.id" data-testid="product-row" class="flex flex-col gap-2 px-3 py-2">
        <div class="flex flex-wrap items-center gap-3">
          <span class="text-[13px] font-semibold text-text-primary">{{ p.label }}</span>
          <span class="font-mono text-[12.5px] text-text-muted">{{ p.id }}</span>
          <span class="text-[12.5px] text-text-secondary">{{ p.unit_label }}</span>
          <div v-if="user" class="ml-auto flex items-center gap-2">
            <button data-testid="up" :class="btn" :disabled="i === 0" aria-label="Move up" @click="onMove(p.id, 'up')">↑</button>
            <button data-testid="down" :class="btn" :disabled="i === products.length - 1" aria-label="Move down" @click="onMove(p.id, 'down')">↓</button>
            <button data-testid="edit" :class="btn" @click="onEdit(p)">Edit</button>
            <button data-testid="remove" :class="btn" :disabled="products.length <= 1" @click="onRemove(p)">Remove</button>
          </div>
        </div>
        <form v-if="user && editingId === p.id" data-testid="edit-form" class="flex flex-wrap items-center gap-2" @submit.prevent="onSave(p.id)">
          <input data-testid="edit-id" :value="p.id" readonly aria-label="Product id" :class="[field, 'font-mono w-[140px] opacity-70']" />
          <input v-model="editLabel" data-testid="edit-label" aria-label="Label" :class="[field, 'w-[160px]']" />
          <input v-model="editUnit" data-testid="edit-unit" aria-label="Unit label" :class="[field, 'w-[160px]']" />
          <button type="submit" :disabled="busy" :class="btn">Save</button>
          <button type="button" :class="btn" @click="editingId = null">Cancel</button>
          <div v-if="editError" data-testid="edit-error" class="basis-full text-[12.5px] text-fail">{{ editError }}</div>
        </form>
      </li>
    </ul>
    <div v-if="rowError" data-testid="row-error" class="text-[12.5px] text-fail">{{ rowError }}</div>

    <template v-if="user">
      <form data-testid="add-form" class="flex flex-wrap items-center gap-2" @submit.prevent="onAdd">
        <input v-model="newId" data-testid="add-id" aria-label="Product id" placeholder="id" required :class="[field, 'font-mono w-[140px]']" />
        <input v-model="newLabel" data-testid="add-label" aria-label="Label" placeholder="Label" required :class="[field, 'w-[160px]']" />
        <input v-model="newUnit" data-testid="add-unit" aria-label="Unit label" placeholder="Unit label" required :class="[field, 'w-[160px]']" />
        <button
          type="submit"
          data-testid="add"
          :disabled="busy"
          class="px-[14px] py-2 rounded-[10px] border border-border-strong bg-bg-card text-brand-purple text-[13px] font-semibold cursor-pointer disabled:opacity-50"
        >Add product</button>
      </form>
      <div v-if="addError" data-testid="add-error" class="text-[12.5px] text-fail">{{ addError }}</div>
    </template>
  </section>
</template>
