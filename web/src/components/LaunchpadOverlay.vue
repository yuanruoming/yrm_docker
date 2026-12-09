<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  open: Boolean,
  apps: { type: Array, default: () => [] },
  statusOf: { type: Function, default: () => '' },
})

const emit = defineEmits(['close', 'launch', 'app-context'])

const query = ref('')
const searchRef = ref(null)

watch(() => props.open, async (val) => {
  if (val) {
    query.value = ''
    await nextTick()
    searchRef.value?.focus()
  }
})

const filteredApps = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.apps
  return props.apps.filter((app) =>
    (app.name || '').toLowerCase().includes(q) ||
    (app.url || '').toLowerCase().includes(q)
  )
})

function handleEnter() {
  if (filteredApps.value.length > 0) {
    emit('launch', filteredApps.value[0])
    emit('close')
  }
}
</script>

<template>
  <Transition name="lp-fade">
    <div v-if="open" class="launchpad-overlay" @click.self="emit('close')">
      <div class="launchpad-inner" @click.self="emit('close')">
        <div class="lp-search-wrap">
          <input
            ref="searchRef"
            v-model="query"
            type="search"
            class="lp-search"
            placeholder="Search..."
            @keydown.enter.prevent="handleEnter"
          />
        </div>

        <div v-if="filteredApps.length" class="lp-grid">
          <button
            v-for="app in filteredApps"
            :key="app.id"
            class="lp-tile"
            @click="emit('launch', app); emit('close')"
            @contextmenu.prevent.stop="emit('app-context', $event, app)"
          >
            <AppIcon :icon="app.icon" :name="app.name" :size="68" :status="statusOf(app)" />
            <span class="lp-name">{{ app.name }}</span>
          </button>
        </div>
        <div v-else class="lp-empty">
          No apps found.
        </div>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.launchpad-overlay {
  position: fixed;
  inset: 0;
  z-index: 40;
  background: rgba(10, 14, 24, 0.56);
  backdrop-filter: blur(28px) saturate(135%);
  display: flex;
  justify-content: center;
  padding: 64px 28px 110px;
  overflow-y: auto;
}
.launchpad-inner {
  width: 100%;
  max-width: 960px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 32px;
}
.lp-search-wrap {
  width: 100%;
  max-width: 380px;
}
.lp-search {
  width: 100%;
  padding: 11px 16px;
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.22);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 14px;
  outline: none;
  text-align: center;
}
.lp-search::placeholder {
  color: rgba(255, 255, 255, 0.55);
}
.lp-search:focus {
  border-color: rgba(255, 255, 255, 0.45);
  background: rgba(255, 255, 255, 0.14);
}
.lp-grid {
  width: 100%;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(110px, 1fr));
  gap: 26px 18px;
  justify-items: center;
}
.lp-tile {
  background: none;
  border: none;
  color: #f3f6fc;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  padding: 8px;
  border-radius: 16px;
  width: 106px;
  transition: transform 0.16s ease, background 0.16s ease;
}
.lp-tile:hover {
  transform: translateY(-4px) scale(1.04);
  background: rgba(255, 255, 255, 0.08);
}
.lp-name {
  font-size: 13px;
  text-align: center;
  line-height: 1.3;
  word-break: break-word;
  text-shadow: 0 1px 4px rgba(0, 0, 0, 0.7);
}
.lp-empty {
  margin-top: 40px;
  color: rgba(255, 255, 255, 0.6);
  font-size: 14px;
}
.lp-fade-enter-active, .lp-fade-leave-active {
  transition: opacity 0.18s ease, transform 0.18s ease;
}
.lp-fade-enter-from, .lp-fade-leave-to {
  opacity: 0;
  transform: scale(1.03);
}
</style>
