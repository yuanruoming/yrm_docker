<script setup>
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import DetailTabs from './DetailTabs.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import { apiFetch } from '../../lib/api'
import { useLiveStats } from './liveStats'
import {
  view, overview, containersOf, projectStatus, containerStatus, portLinks, externalHint, SELF_HINT,
  composeMenu, runComposeAction, openEditCompose, openContainer, containerContextMenu, formatMem,
} from './useDocker'

const props = defineProps({
  project: { type: Object, required: true },
  active: Boolean, // window open and this view shown
})

const TABS = [
  { key: 'info', label: 'Info' },
  { key: 'yaml', label: 'YAML' },
  { key: 'terminal', label: 'Terminal' },
  { key: 'logs', label: 'Logs' },
]

const tab = computed({
  get: () => (TABS.some((t) => t.key === view.value?.tab) ? view.value.tab : 'info'),
  set: (v) => { if (view.value) view.value = { ...view.value, tab: v } },
})

const p = computed(() => props.project)
const running = computed(() => (p.value.running || 0) > 0)
const members = computed(() => containersOf(p.value))
const logSources = computed(() => members.value.map((c) => ({ id: c.id, label: c.composeService || c.name })))
const runningMembers = computed(() => members.value.filter((c) => c.state === 'running'))

// ---- Info: live usage per service ----
const stats = useLiveStats(() => props.active && tab.value === 'info' && running.value)

const totals = computed(() => {
  let cpu = 0
  let mem = 0
  let has = false
  for (const c of members.value) {
    const st = stats.value[c.id]
    if (st) { has = true; cpu += st.cpuPercent || 0; mem += st.memUsage || 0 }
  }
  return { cpu, mem, has }
})

function cpuBar(st) {
  return Math.min(100, (st?.cpuPercent || 0) / (overview.value.ncpu || 1))
}

function memBar(st) {
  const limit = st?.memLimit || overview.value.memTotalBytes || 0
  return limit && st ? Math.min(100, (st.memUsage / limit) * 100) : 0
}

// ---- Logs: a service picked on Info pre-filters the merged view ----
const logFilter = ref(view.value?.service || '')

function showLogs(c) {
  logFilter.value = c.id
  tab.value = 'logs'
}

// ---- Terminal: which service to open a shell in ----
const termId = ref('')
watch(runningMembers, (list) => {
  if (!list.some((c) => c.id === termId.value)) termId.value = list[0]?.id || ''
}, { immediate: true })

function showTerminal(c) {
  termId.value = c.id
  tab.value = 'terminal'
}

// ---- YAML (read-only here; editing uses the editor, only when stopped) ----
const yaml = ref('')
const yamlError = ref('')
const yamlLoading = ref(false)

async function loadYaml() {
  if (!p.value.dir) return
  yamlLoading.value = true
  yamlError.value = ''
  try {
    const data = await apiFetch(`/api/docker/compose/file?dir=${encodeURIComponent(p.value.dir)}`)
    yaml.value = data.content || ''
  } catch (e) {
    yamlError.value = e.message
  } finally {
    yamlLoading.value = false
  }
}

watch(() => [tab.value, props.active, p.value.dir], ([t, on]) => {
  if (t === 'yaml' && on) loadYaml()
}, { immediate: true })
</script>

<template>
  <div class="dt">
    <div class="dt-head">
      <div class="item-icon"><Icon name="compose" :size="18" /></div>
      <div class="c-meta">
        <div class="c-title">
          <span class="dt-name">{{ p.name }}</span>
          <span class="pill" :class="projectStatus(p).cls"><i></i>{{ projectStatus(p).label }}<template v-if="p.total"> · {{ p.running }}/{{ p.total }}</template></span>
          <span v-if="p.self" class="badge compose">This app</span>
          <span v-if="!p.dir" class="badge" :title="externalHint(p)">External</span>
        </div>
        <div class="c-sub">{{ p.dir ? `${p.dir}/${p.file}` : (p.configFiles || 'Compose file not mounted in yrm_home') }}</div>
      </div>
      <div class="item-actions">
        <button v-if="!running" class="prim-btn start" :disabled="p.self" :title="p.self ? SELF_HINT : 'Start'" @click="runComposeAction(p, 'up')">
          <Icon name="play" :size="12" /><span>Start</span>
        </button>
        <button v-else class="prim-btn stop" :disabled="p.self" :title="p.self ? SELF_HINT : 'Stop'" @click="runComposeAction(p, 'stop')">
          <Icon name="stop" :size="11" /><span>Stop</span>
        </button>
        <ActionMenu :items="composeMenu(p)" />
      </div>
    </div>

    <!-- INFO: summary + one card per service -->
    <div v-if="tab === 'info'" class="dt-body">
      <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
      <div class="dt-scroll">
        <div class="pj-sum">
          <div class="pj-stat"><span>Containers</span><b>{{ p.running || 0 }}<small> / {{ members.length }} running</small></b></div>
          <div class="pj-stat"><span>CPU</span><b>{{ totals.has ? totals.cpu.toFixed(1) + '%' : '—' }}</b></div>
          <div class="pj-stat"><span>Memory</span><b>{{ totals.has ? formatMem(totals.mem) : '—' }}</b></div>
        </div>

        <div class="svc-grid">
          <div v-for="c in members" :key="c.id" class="card svc-card" @contextmenu="containerContextMenu($event, c)">
            <div class="svc-top">
              <span class="dot" :class="containerStatus(c).cls"></span>
              <button class="svc-name" title="Open container" @click="openContainer(c)">{{ c.composeService || c.name }}</button>
              <span class="svc-spacer"></span>
              <button class="mini-btn" title="Terminal" :disabled="c.state !== 'running'" @click="showTerminal(c)"><Icon name="terminal" :size="14" /></button>
              <button class="mini-btn" title="Logs" @click="showLogs(c)"><Icon name="logs" :size="14" /></button>
            </div>
            <dl class="svc-kv">
              <div><dt>Status</dt><dd>{{ c.status }}</dd></div>
              <div><dt>Image</dt><dd :title="c.image">{{ c.image }}</dd></div>
              <div>
                <dt>Ports</dt>
                <dd class="ports">
                  <template v-for="pl in portLinks(c)" :key="pl.label">
                    <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
                    <span v-else class="port muted">{{ pl.label }}</span>
                  </template>
                  <template v-if="!portLinks(c).length">—</template>
                </dd>
              </div>
            </dl>
            <div v-if="c.state === 'running'" class="svc-usage">
              <div class="us-metric">
                <span class="svc-lbl">CPU</span>
                <div class="bar"><i class="cpu" :style="{ width: cpuBar(stats[c.id]) + '%' }"></i></div>
                <span>{{ stats[c.id] ? stats[c.id].cpuPercent.toFixed(1) + '%' : '…' }}</span>
              </div>
              <div class="us-metric">
                <span class="svc-lbl">Mem</span>
                <div class="bar"><i class="mem" :style="{ width: memBar(stats[c.id]) + '%' }"></i></div>
                <span>{{ stats[c.id] ? formatMem(stats[c.id].memUsage) : '…' }}</span>
              </div>
            </div>
          </div>
        </div>
        <div v-if="!members.length" class="empty-ok">No containers yet. Click Start to create them.</div>
      </div>
    </div>

    <!-- YAML -->
    <div v-else-if="tab === 'yaml'" class="dt-body">
      <div class="dt-bar">
        <DetailTabs v-model="tab" :tabs="TABS" />
        <span class="dt-spacer"></span>
        <template v-if="p.dir">
          <span v-if="running" class="muted dt-hint">Stop the project to edit</span>
          <button class="btn small" :disabled="running" @click="openEditCompose(p)"><Icon name="edit" :size="13" /><span>Edit</span></button>
        </template>
      </div>
      <pre v-if="p.dir" class="dt-yaml">{{ yamlLoading && !yaml ? 'Loading…' : (yamlError || yaml) }}</pre>
      <div v-else class="empty-ok dt-msg">{{ externalHint(p) }}</div>
    </div>

    <!-- TERMINAL -->
    <div v-else-if="tab === 'terminal'" class="dt-body">
      <TerminalView v-if="termId" :container-id="termId" :active="active">
        <template #left>
          <DetailTabs v-model="tab" :tabs="TABS" />
          <select v-if="runningMembers.length > 1" v-model="termId" class="text-in dt-select" title="Service">
            <option v-for="c in runningMembers" :key="c.id" :value="c.id">{{ c.composeService || c.name }}</option>
          </select>
        </template>
      </TerminalView>
      <template v-else>
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok">No running containers. Start the project first.</div>
      </template>
    </div>

    <!-- LOGS: merged, prefixed by service -->
    <div v-else-if="tab === 'logs'" class="dt-body">
      <LogViewer v-if="logSources.length" :sources="logSources" :active="active" :initial-filter="logFilter" :name="p.name">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </LogViewer>
      <template v-else>
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok">No containers yet. Start the project to see its logs.</div>
      </template>
    </div>
  </div>
</template>
