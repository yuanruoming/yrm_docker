<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import { categories, groupApps } from '../lib/categories'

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

// The category bar lists every group, also while searching: it must not change its height.
const allGroups = computed(() => groupApps(props.apps, categories.value))
const groups = computed(() => {
  const found = new Set(filteredApps.value)
  return allGroups.value.map((g) => ({ ...g, apps: g.apps.filter((a) => found.has(a)) })).filter((g) => g.apps.length)
})
const hasApps = (g) => groups.value.some((x) => x.id === g.id)
const goTo = (g) => document.getElementById(`lp-cat-${g.id}`)?.scrollIntoView({ behavior: 'smooth' })

function closeOnBackground(ev) {
  if (!ev.target.closest('button, input')) emit('close')
}

function handleEnter() {
  if (groups.value.length > 0) {
    emit('launch', groups.value[0].apps[0])
    emit('close')
  }
}
</script>

<template>
  <Transition name="lp-fade">
    <div v-if="open" class="launchpad-overlay" @click="closeOnBackground">
      <div class="lp-head">
        <input
          ref="searchRef"
          v-model="query"
          type="search"
          class="lp-search"
          placeholder="Search..."
          @keydown.enter.prevent="handleEnter"
        />
        <div v-if="allGroups[0]?.name" class="lp-cats">
          <button v-for="g in allGroups" :key="g.id" :disabled="!hasApps(g)" @click="goTo(g)">{{ g.name }}</button>
        </div>
      </div>

      <div class="lp-scroll">
        <section v-for="g in groups" :id="`lp-cat-${g.id}`" :key="g.id" class="lp-group">
          <h3 v-if="g.name">{{ g.name }}</h3>
          <div class="lp-grid">
            <button
              v-for="app in g.apps"
              :key="app.id"
              class="lp-tile"
              @click="emit('launch', app); emit('close')"
              @contextmenu.prevent.stop="emit('app-context', $event, app)"
            >
              <AppIcon :icon="app.icon" :name="app.name" :size="68" :status="statusOf(app)" />
              <span class="lp-name">{{ app.name }}</span>
            </button>
          </div>
        </section>
        <div v-if="!groups.length" class="lp-empty">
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
  flex-direction: column;
  padding-top: min(64px, 7vh);
}
/* Search and categories stay while the apps scroll below them. */
.lp-head { flex: none; display: flex; flex-direction: column; align-items: center; gap: 16px; padding: 0 28px; }
.lp-cats { max-width: 960px; display: flex; flex-wrap: wrap; justify-content: center; gap: 6px; }
.lp-cats button {
  padding: 5px 13px;
  border: none;
  border-radius: 99px;
  background: rgba(255, 255, 255, 0.1);
  color: rgba(255, 255, 255, 0.8);
  font-size: 13px;
  cursor: pointer;
}
.lp-cats button:hover:not(:disabled) { background: rgba(255, 255, 255, 0.18); color: #fff; }
.lp-cats button:disabled { opacity: 0.4; cursor: default; }
.lp-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 24px max(28px, calc(50% - 480px)) 110px;
  mask-image: linear-gradient(transparent, #000 20px);
}
.lp-group { scroll-margin-top: 20px; }
.lp-group + .lp-group { margin-top: 28px; }
.lp-group h3 { margin: 0 0 10px 12px; font-size: 14px; font-weight: 600; color: rgba(255, 255, 255, 0.75); text-shadow: 0 1px 4px rgba(0, 0, 0, 0.6); }
.lp-search {
  width: 100%;
  max-width: 380px;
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
  text-align: center;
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
