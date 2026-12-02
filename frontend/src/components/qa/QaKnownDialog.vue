<script setup lang="ts">
import { computed, ref } from 'vue'
import type { QaFailure, QaMarkRequest } from '../../types/qa'

const props = defineProps<{ failure: QaFailure; error: string }>()
const emit = defineEmits<{ submit: [req: QaMarkRequest]; cancel: [] }>()

const ticket = ref('')
const title = ref(props.failure.build_title)
const allMajors = ref(false)
const canSubmit = computed(() => ticket.value.trim() !== '')

function onSubmit() {
  if (!canSubmit.value) return
  emit('submit', { key: props.failure.key, major: props.failure.major, all_majors: allMajors.value, ticket: ticket.value.trim(), title: title.value.trim() })
}

const INPUT = 'rounded-[8px] border border-border bg-bg-card-2 px-2.5 py-1.5 text-[13px] text-text-primary'
</script>

<template>
  <div class="fixed inset-0 z-50 grid place-items-center bg-black/40 p-4" @click.self="emit('cancel')">
    <form role="dialog" aria-modal="true" aria-label="Mark known failure" class="flex w-full max-w-[460px] flex-col gap-3 rounded-[14px] border border-border bg-bg-card p-5" @submit.prevent="onSubmit">
      <h3 class="m-0 text-[15px] font-bold text-text-primary">Mark known failure</h3>
      <p class="m-0 text-[12px] text-text-secondary">PG {{ failure.major }} · {{ failure.project }} · {{ failure.build_title }}</p>
      <label class="flex flex-col gap-1 text-[12px] text-text-secondary">Ticket
        <input v-model="ticket" data-testid="ticket-input" :class="INPUT" placeholder="PG-1234" autofocus />
      </label>
      <label class="flex flex-col gap-1 text-[12px] text-text-secondary">Title (optional)
        <input v-model="title" data-testid="title-input" :class="INPUT" />
      </label>
      <fieldset class="m-0 flex flex-col gap-1 border-none p-0 text-[13px] text-text-primary">
        <label class="flex items-center gap-2"><input v-model="allMajors" data-testid="scope-this" type="radio" name="scope" :value="false" /> This major only</label>
        <label class="flex items-center gap-2"><input v-model="allMajors" data-testid="scope-all" type="radio" name="scope" :value="true" /> All majors</label>
      </fieldset>
      <div v-if="error" role="alert" class="rounded-[8px] border border-border bg-fail-tint px-3 py-2 text-[12px] text-fail">{{ error }}</div>
      <div class="flex justify-end gap-2">
        <button data-testid="cancel" type="button" class="cursor-pointer rounded-[8px] border border-border bg-bg-card-2 px-3 py-1.5 text-[13px] text-text-primary" @click="emit('cancel')">Cancel</button>
        <button data-testid="submit" type="submit" :disabled="!canSubmit" class="cursor-pointer rounded-[8px] border border-border bg-brand-purple px-3 py-1.5 text-[13px] font-semibold text-white disabled:cursor-not-allowed disabled:opacity-50">Mark known</button>
      </div>
    </form>
  </div>
</template>
