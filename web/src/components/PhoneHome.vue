<script setup>
// Home of the phone layout: is everything running, and start what is not.
import { computed, reactive, ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import Icon from './Icon.vue'
import { homeRows, homeStatus, issueText, sortForHome, summarize } from '../lib/health'
import { hostNow, useLiveStats } from './docker/liveStats'
import {
  allRunning, composeContextMenu, composeProjects, containers, containersOf, loaded, overview,
  projectKey, projectStatus, runComposeAction, useDockerData,
} from './docker/useDocker'

const props = defineProps({
  active: Boolean,
  title: { type: String, default: '' },
  apps: { type: Array, default: () => [] },
  statusOf: { type: Function, required: true },
})
const emit = defineEmits(['go', 'launch', 'app-context'])

useDockerData(() => props.active)
useLiveStats(() => props.active)

const status = computed(() => {
  if (!loaded.value) return { level: '', text: 'Loading…' }
  if (!overview.value.available) return { level: 'bad', text: 'Docker is not available' }
  return homeStatus(composeProjects.value, containers.value)
})

// ---- System ----
const GB = 1024 ** 3
const rings = computed(() => {
  const { cpu, memUsed, memTotal } = hostNow.value
  return [
    { label: 'CPU', percent: cpu, value: memTotal ? `${Math.round(cpu)}%` : '—', color: '#60a5fa' },
    {
      label: memTotal ? `Memory · ${Math.round(memTotal / GB)} GB` : 'Memory',
      percent: memTotal ? (memUsed / memTotal) * 100 : 0,
      value: memTotal ? `${(memUsed / GB).toFixed(1)} GB` : '—',
      color: '#a78bfa',
    },
  ]
})

// ---- Projects ----
// Sorted when the page opens and then left alone: a row must not move away under the finger.
const order = ref([])
const names = computed(() => composeProjects.value.map(projectKey).sort().join('\n'))
watch(() => [props.active, names.value, containers.value.length > 0], () => {
  const sorted = sortForHome(composeProjects.value, containersOf)
  order.value = sorted.slice(0, homeRows(sorted)).map(projectKey)
}, { immediate: true })
const rows = computed(() => order.value.map((k) => composeProjects.value.find((p) => projectKey(p) === k)).filter(Boolean))

const issueOf = (p) => summarize(containersOf(p)).issues[0]

const busy = reactive({})
async function toggle(p) {
  const key = projectKey(p)
  busy[key] = true
  try {
    await runComposeAction(p, allRunning(p) ? 'stop' : 'up')
  } finally {
    delete busy[key]
  }
}
</script>

<template>
  <main v-show="active" class="ph">
    <header class="ph-head">
      <h1>{{ title }}</h1>
      <p :class="status.level"><i></i>{{ status.text }}</p>
    </header>

    <button class="ph-card ph-sys" @click="emit('go', { name: 'docker', tab: 'overview' })">
      <span v-for="r in rings" :key="r.label" class="ph-ring">
        <svg viewBox="0 0 42 42" aria-hidden="true">
          <circle cx="21" cy="21" r="15.915" stroke="rgba(255,255,255,0.08)" />
          <circle cx="21" cy="21" r="15.915" :stroke="r.color" class="val" :stroke-dasharray="`${r.percent} 100`" />
        </svg>
        <b>{{ r.value }}</b>
        <span>{{ r.label }}</span>
      </span>
    </button>

    <section v-if="rows.length" class="ph-card">
      <div class="ph-title">
        <h2>Projects</h2>
        <button @click="emit('go', { name: 'docker', tab: 'compose' })">View all ({{ composeProjects.length }})<Icon name="chevron" :size="14" /></button>
      </div>
      <div v-for="p in rows" :key="projectKey(p)" class="ph-row" @click="emit('go', { name: 'docker', project: p })" @contextmenu="composeContextMenu($event, p)">
        <i class="ph-dot" :class="issueOf(p) ? 'bad' : projectStatus(p).cls"></i>
        <div class="ph-name">
          <b>{{ p.name }}</b>
          <span v-if="issueOf(p)" class="bad">{{ issueText(issueOf(p)) }}</span>
          <span v-else>{{ projectStatus(p).label }}<template v-if="p.total"> · {{ p.running }}/{{ p.total }}</template></span>
        </div>
        <button
          v-if="!p.self"
          class="btn ph-act"
          :class="{ start: !allRunning(p), busy: busy[projectKey(p)] }"
          :disabled="busy[projectKey(p)]"
          @click.stop="toggle(p)"
        ><Icon :name="allRunning(p) ? 'stop' : 'play'" :size="12" /><span>{{ allRunning(p) ? 'Stop' : 'Start' }}</span></button>
      </div>
    </section>

    <section v-if="apps.length" class="ph-card">
      <div class="ph-title"><h2>Apps</h2></div>
      <div class="ph-apps">
        <button v-for="a in apps" :key="a.id" @click="emit('launch', a)" @contextmenu="emit('app-context', $event, a)">
          <AppIcon :icon="a.icon" :name="a.name" :size="52" :status="statusOf(a)" />
          <span>{{ a.name }}</span>
        </button>
      </div>
    </section>
  </main>
</template>

<style scoped>
.ph {
  position: fixed;
  inset: 0 0 var(--bar-h);
  overflow-y: auto;
  padding: 18px 14px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ph > * { flex: none; }
.ph-head { padding: 2px 4px; }
.ph-head h1 { font-size: 22px; font-weight: 600; }
.ph-head p { display: flex; align-items: center; gap: 8px; margin-top: 5px; font-size: 14px; color: var(--c-text-2); }
.ph-head i, .ph-dot { width: 9px; height: 9px; flex: none; border-radius: 50%; background: #64748b; }
.ph-head .ok i, .ph-dot.running { background: var(--c-success); }
.ph-head .warn i, .ph-dot.partial { background: var(--c-warn); }
.ph-head .bad i, .ph-dot.bad { background: var(--c-danger); }

.ph-card {
  width: 100%;
  border: 1px solid var(--c-border);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.05);
  color: var(--c-text);
}
.ph-title { display: flex; align-items: center; justify-content: space-between; padding: 14px 16px 6px; }
.ph-title h2 { font-size: 15px; font-weight: 600; }
.ph-title button { display: flex; align-items: center; gap: 2px; margin: -8px -8px -8px 0; padding: 8px; border: none; background: none; color: var(--c-text-3); font-size: 13px; }
.ph-title .ico { transform: rotate(-90deg); }

.ph-sys { display: flex; justify-content: space-evenly; padding: 18px 10px 14px; }
.ph-ring { position: relative; width: 112px; display: flex; flex-direction: column; align-items: center; gap: 8px; font-size: 13px; color: var(--c-text-2); white-space: nowrap; }
.ph-ring svg { width: 104px; height: 104px; transform: rotate(-90deg); }
.ph-ring circle { fill: none; stroke-width: 3.4; }
.ph-ring .val { stroke-linecap: round; transition: stroke-dasharray 0.4s ease; }
.ph-ring b { position: absolute; top: 0; height: 104px; display: grid; place-items: center; font-size: 18px; font-weight: 600; font-variant-numeric: tabular-nums; color: var(--c-text); }

.ph-row { display: flex; align-items: center; gap: 12px; min-height: 62px; padding: 8px 14px 8px 16px; }
.ph-row + .ph-row { border-top: 1px solid var(--c-border); }
.ph-name { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.ph-name b { font-size: 15px; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ph-name span { font-size: 12.5px; color: var(--c-text-3); }
.ph-name .bad { color: var(--c-danger-text); }
.ph-act { min-width: 86px; height: 40px; font-size: 13.5px; }
.ph-act.start { background: rgba(34, 197, 94, 0.2); border-color: rgba(74, 222, 128, 0.45); color: #bbf7d0; }
.ph-act.start.busy { color: transparent; }

.ph-apps { display: grid; grid-template-columns: repeat(auto-fill, minmax(76px, 1fr)); gap: 14px 4px; padding: 8px 8px 16px; }
.ph-apps button { min-width: 0; display: flex; flex-direction: column; align-items: center; gap: 7px; border: none; background: none; color: var(--c-text); font-size: 12px; }
.ph-apps button > span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
