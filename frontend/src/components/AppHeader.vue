<script setup lang="ts">
import type { MainTab } from '../composables/useUrlState'
import { useAuth, login, logout } from '../composables/useAuth'
import { useUpgrades } from '../composables/useUpgrades'
import { useRelease } from '../composables/useRelease'
import { useCveReport } from '../composables/useCveReport'
import { useProducts } from '../composables/useProducts'
import ProductSwitcher from './ProductSwitcher.vue'

const { updateAvailable } = useUpgrades()
const { enabled: releaseEnabled } = useRelease()
const { newCount } = useCveReport()
const { products, selectedId, selected: product, isDefault: defaultProduct } = useProducts()

defineProps<{
  theme: 'light' | 'dark'
  mainTab: MainTab
  qaEnabled?: boolean
}>()
const emit = defineEmits<{
  'toggle-theme': []
  'update:main-tab': [tab: MainTab]
}>()
const { user, authEnabled, signedIn } = useAuth()

async function onSignOut() {
  await logout()
  emit('update:main-tab', 'overview')
}
</script>

<template>
  <header class="flex items-center justify-between gap-5">
    <div class="flex items-center gap-3 min-w-0">
      <div class="flex flex-col gap-[1px] min-w-0">
        <h1 class="m-0 truncate text-[17px] sm:text-[21px] font-bold tracking-[-0.01em] text-text-primary">Percona OBS Dashboard</h1>
        <span class="hidden sm:block text-[12.5px] text-text-muted">Failure-first build monitor across every subproject of a product</span>
      </div>
    </div>
    <div class="flex items-center gap-3">
      <ProductSwitcher :products="products" :selected-id="product.id" @select="selectedId = $event" />
      <div class="tab-switcher">
        <button
          class="tab-pill"
          :class="{ active: mainTab === 'overview' }"
          @click="emit('update:main-tab', 'overview')"
        >
          Overview
        </button>
        <button
          class="tab-pill"
          :class="{ active: mainTab === 'board' }"
          @click="emit('update:main-tab', 'board')"
        >
          Builds
        </button>
        <button
          class="tab-pill"
          :class="{ active: mainTab === 'artifacts' }"
          @click="emit('update:main-tab', 'artifacts')"
        >
          Artifacts
        </button>
        <button
          data-testid="cves-tab"
          class="tab-pill"
          :class="{ active: mainTab === 'cves' }"
          @click="emit('update:main-tab', 'cves')"
        >
          CVEs
          <span v-if="newCount > 0" data-testid="cves-new-badge" class="ml-[6px] inline-block px-[6px] py-[1px] rounded-full bg-warn-tint text-warn text-[10.5px] font-bold leading-[1.4] align-middle">{{ newCount }} new</span>
        </button>
        <button
          v-if="qaEnabled && defaultProduct"
          data-testid="qa-tab"
          class="tab-pill"
          :class="{ active: mainTab === 'qa' }"
          @click="emit('update:main-tab', 'qa')"
        >
          QA
        </button>
        <button
          v-if="signedIn && releaseEnabled"
          data-testid="release-tab"
          class="tab-pill"
          :class="{ active: mainTab === 'release' }"
          @click="emit('update:main-tab', 'release')"
        >
          Release
        </button>
        <button
          v-if="signedIn"
          data-testid="settings-tab"
          class="tab-pill"
          :class="{ active: mainTab === 'settings' }"
          @click="emit('update:main-tab', 'settings')"
        >
          Settings
          <span v-if="updateAvailable" data-testid="update-dot" class="ml-[6px] inline-block w-[7px] h-[7px] rounded-full bg-warn align-middle" aria-label="Update available"></span>
        </button>
      </div>
    </div>
    <div class="shrink-0 flex items-center gap-2">
      <template v-if="authEnabled">
        <template v-if="signedIn">
          <span data-testid="user-email" class="hidden md:inline text-[12.5px] text-text-muted font-mono truncate max-w-[220px]">{{ user }}</span>
          <button data-testid="sign-out" class="auth-btn" @click="onSignOut">Sign out</button>
        </template>
        <button v-else data-testid="sign-in" class="auth-btn" @click="login">Sign in</button>
      </template>
      <button
        @click="emit('toggle-theme')"
        class="shrink-0 inline-flex items-center gap-2 px-[14px] py-2 rounded-[10px] border border-border bg-bg-card text-text-secondary [font-family:inherit] text-[13px] font-semibold cursor-pointer"
      >
        <span class="w-2 h-2 rounded-full bg-brand-purple"></span>
        <span class="hidden sm:inline">{{ theme === 'dark' ? 'Dark' : 'Light' }} mode</span>
      </button>
    </div>
  </header>
</template>

<style scoped>
.tab-switcher {
  @apply flex gap-[2px] bg-bg-muted p-[3px] rounded-[11px] border border-border;
}

.tab-pill {
  @apply py-[5px] px-[14px] rounded-[8px] text-[13px] font-medium cursor-pointer border border-transparent bg-transparent text-text-muted;
  transition: background 0.15s, color 0.15s, box-shadow 0.15s;
}

.tab-pill.active {
  @apply bg-bg-card text-brand-purple border-border-strong shadow-[0_1px_2px_rgba(0,0,0,0.12)];
}
.auth-btn {
  @apply inline-flex items-center px-[12px] py-2 rounded-[10px] border border-border bg-bg-card text-text-secondary text-[13px] font-semibold cursor-pointer;
  font-family: inherit;
}
</style>
