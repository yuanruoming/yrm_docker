<script setup>
// Home of the phone layout: is everything running, and start what is not.
import { computed, ref, watch } from 'vue'
import AppIcon from '../AppIcon.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneTiles from './PhoneTiles.vue'
import RunButton from './RunButton.vue'
import { categories, groupApps } from '../../lib/categories'
import { homeStatus, sortForHome } from '../../lib/health'
import { busy, projectRow, toggleProject } from './run'
import {
  allRunning, composeContextMenu, composeProjects, containers, containersOf, loaded, openProject, overview, projectKey,
} from '../docker/useDocker'

const props = defineProps({
  active: Boolean,
  title: { type: String, default: '' },
  apps: { type: Array, default: () => [] },
  statusOf: { type: Function, required: true },
})
const emit = defineEmits(['page', 'launch', 'app-context'])

const groups = computed(() => groupApps(props.apps, categories.value))
const grouped = computed(() => !!groups.value[0]?.name)
const goTo = (g) => document.getElementById(`ph-cat-${g.id}`)?.scrollIntoView({ behavior: 'smooth' })

const status = computed(() => {
  if (!loaded.value) return { level: '', text: 'Loading…' }
  if (!overview.value.available) return { level: 'bad', text: 'Docker is not available' }
  return homeStatus(composeProjects.value, containers.value)
})

// Sorted when the page opens and then left alone: a row must not move away under the finger.
const ROWS = 5
const order = ref([])
const names = computed(() => composeProjects.value.map(projectKey).sort().join('\n'))
watch([() => props.active, names, () => containers.value.length > 0], () => {
  order.value = sortForHome(composeProjects.value, containersOf).slice(0, ROWS).map(projectKey)
}, { immediate: true })
const rows = computed(() => order.value.map((k) => composeProjects.value.find((p) => projectKey(p) === k)).filter(Boolean))
</script>

<template>
  <main class="ph">
    <header class="ph-head">
      <h1>{{ title }}</h1>
      <p :class="status.level">{{ status.text }}</p>
    </header>

    <PhoneTiles @click="emit('page', 'overview')" />

    <template v-if="rows.length">
      <div class="pu-group"><span>Projects</span><button @click="emit('page', 'compose')">View all</button></div>
      <div class="pu-list">
        <PhoneRow v-for="p in rows" :key="projectKey(p)" v-bind="projectRow(p)" class="tap" @click="openProject(p)" @contextmenu="composeContextMenu($event, p)">
          <RunButton v-if="!p.self" :on="allRunning(p)" :busy="busy[projectKey(p)]" @click.stop="toggleProject(p)" />
        </PhoneRow>
      </div>
    </template>

    <template v-if="apps.length">
      <div class="pu-group"><span>Apps</span></div>
      <div v-if="grouped" class="ph-cats">
        <button v-for="g in groups" :key="g.id" @click="goTo(g)">{{ g.name }}</button>
      </div>
      <section v-for="g in groups" :id="`ph-cat-${g.id}`" :key="g.id" class="ph-cat">
        <h2 v-if="g.name">{{ g.name }}</h2>
        <div class="ph-apps">
          <button v-for="a in g.apps" :key="a.id" @click="emit('launch', a)" @contextmenu="emit('app-context', $event, a)">
            <AppIcon :icon="a.icon" :name="a.name" :size="54" :status="statusOf(a)" />
            <span>{{ a.name }}</span>
          </button>
        </div>
      </section>
    </template>
  </main>
</template>

<style scoped>
.ph { position: fixed; inset: 0 0 var(--bar-h); overflow-y: auto; padding: 22px 14px 20px; background: var(--ph-bg); color: var(--c-text); }
.ph-head { padding: 0 6px 18px; }
.ph-head h1 { font-size: 26px; font-weight: 600; line-height: 1.25; }
.ph-head p { margin-top: 2px; font-size: 14.5px; color: var(--c-text-2); }
.ph-head .bad { color: #f87171; }
.ph-cats { position: sticky; top: -22px; z-index: 1; display: flex; gap: 8px; margin: 0 -14px; padding: 8px 14px; overflow-x: auto; scrollbar-width: none; background: var(--ph-bg); }
.ph-cats::-webkit-scrollbar { display: none; }
.ph-cats button { flex: none; height: 36px; padding: 0 15px; border: none; border-radius: 99px; background: var(--ph-card-2); color: var(--c-text-2); font-size: 13.5px; }
.ph-cat { scroll-margin-top: 56px; }
.ph-cat h2 { padding: 12px 6px 8px; font-size: 13px; font-weight: 600; color: var(--c-text-2); }
.ph-apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(78px, 1fr)); gap: 16px 4px; padding-top: 4px; }
.ph-apps button { min-width: 0; display: flex; flex-direction: column; align-items: center; gap: 7px; border: none; background: none; color: var(--c-text-2); font-size: 12.5px; }
.ph-apps button > span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
