<script setup>
// Apps from the home page inside the panel, one tab each. A tab's page runs until the tab
// is closed, also while the window is minimized or another window is shown.
import { computed, nextTick, reactive, ref, watch } from 'vue'
import AppFrame from './AppFrame.vue'
import AppIcon from './AppIcon.vue'
import Icon from './Icon.vue'
import WindowShell from './WindowShell.vue'
import { activeTab, closeTab, selectTab, tabs } from '../lib/appTabs'

const props = defineProps({
  open: Boolean,
  apps: { type: Array, required: true },
})
const emit = defineEmits(['close', 'minimize'])

const shownTabs = computed(() => tabs.value
  .map((t) => ({ ...t, app: props.apps.find((a) => a.id === t.id) }))
  .filter((t) => t.app))
const current = computed(() => shownTabs.value.find((t) => t.id === activeTab.value)?.app)

// The panel cannot call reload() on a page of another origin: a new frame does the same.
const rounds = reactive({})
function reload() {
  rounds[activeTab.value] = (rounds[activeTab.value] || 0) + 1
}

const openInBrowser = () => window.open(current.value.url, '_blank', 'noopener,noreferrer')

const strip = ref(null)
watch(() => [props.open, activeTab.value], async () => {
  await nextTick()
  strip.value?.querySelector('.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
})
</script>

<template>
  <WindowShell :open="open" bare minimizable :escape="() => emit('minimize')" @minimize="emit('minimize')" @close="emit('close')">
    <template #heading>
      <div ref="strip" class="aw-tabs">
        <div
          v-for="t in shownTabs"
          :key="t.id"
          class="aw-tab"
          :class="{ active: t.id === activeTab }"
          @mousedown.middle.prevent
          @auxclick.middle="closeTab(t.id)"
        >
          <button class="aw-pick" @click="selectTab(t.id)">
            <AppIcon :icon="t.app.icon" :name="t.app.name" :size="18" />
            <span>{{ t.app.name }}</span>
          </button>
          <button class="aw-x" @click="closeTab(t.id)"><Icon name="x" :size="12" /></button>
        </div>
      </div>
    </template>
    <template #actions>
      <button class="icon-btn" @click="reload"><Icon name="restart" :size="14" /></button>
      <button class="icon-btn" @click="openInBrowser"><Icon name="tab" :size="14" /></button>
    </template>
    <div class="aw-page">
      <template v-for="t in shownTabs" :key="t.id">
        <AppFrame v-if="t.loaded" :key="`${rounds[t.id] || 0} ${t.app.url}`" :app="t.app" :shown="open && t.id === activeTab" @open-tab="openInBrowser" />
      </template>
    </div>
  </WindowShell>
</template>

<style scoped>
.aw-page { position: relative; flex: 1; min-height: 0; }
.aw-tabs { flex: 1; min-width: 0; display: flex; gap: 4px; overflow-x: auto; scrollbar-width: none; }
.aw-tabs::-webkit-scrollbar { display: none; }
.aw-tab {
  flex: 0 1 190px;
  min-width: 92px;
  height: 30px;
  display: flex;
  align-items: center;
  padding-right: 4px;
  border-radius: 9px;
  color: var(--c-text-2);
}
.aw-tab:hover { background: var(--c-hover); }
.aw-tab.active { background: rgba(255, 255, 255, 0.11); color: var(--c-text); }
.aw-tab button { border: none; background: none; color: inherit; cursor: pointer; }
.aw-pick {
  flex: 1;
  min-width: 0;
  height: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 4px 0 8px;
  font: inherit;
  font-size: var(--fs-sm);
  font-weight: 500;
  text-align: left;
}
.aw-pick span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.aw-tab .aw-x { flex: none; display: grid; place-items: center; width: 20px; height: 20px; border-radius: 6px; color: var(--c-text-3); }
.aw-tab .aw-x:hover { background: rgba(255, 255, 255, 0.14); color: #fff; }
</style>
