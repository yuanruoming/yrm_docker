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
  view, overview, composeProjects, containerStatus, portLinks, containerMenu, runContainerAction, openProject,
  formatMem,
} from './useDocker'

const props = defineProps({
  container: { type: Object, required: true },
  active: Boolean,
})

const TABS = [
  { key: 'info', label: 'Info' },
  { key: 'terminal', label: 'Terminal' },
  { key: 'logs', label: 'Logs' },
]

const tab = computed({
  get: () => (TABS.some((t) => t.key === view.value?.tab) ? view.value.tab : 'info'),
  set: (v) => { if (view.value) view.value = { ...view.value, tab: v } },
})

const c = computed(() => props.container)
const running = computed(() => c.value.state === 'running')
const logSources = computed(() => [{ id: c.value.id, label: c.value.composeService || c.value.name }])

function goProject() {
  const p = composeProjects.value.find((x) => x.name.toLowerCase() === (c.value.composeProject || '').toLowerCase())
  if (p) openProject(p)
}

// ---- Info: the basics only (the full config is in the compose YAML) ----
const info = ref(null)
const infoError = ref('')

async function loadInfo() {
  infoError.value = ''
  try {
    info.value = await apiFetch(`/api/docker/containers/${encodeURIComponent(c.value.id)}`)
  } catch (e) {
    infoError.value = e.message
  }
}

watch(() => [tab.value, props.active, c.value.id, c.value.state], ([t, on]) => {
  if (t === 'info' && on) loadInfo()
}, { immediate: true })

const statsById = useLiveStats(() => props.active && tab.value === 'info' && running.value)
const st = computed(() => statsById.value[c.value.id] || null)

const cpuBar = computed(() => Math.min(100, (st.value?.cpuPercent || 0) / (overview.value.ncpu || 1)))
const memLimit = computed(() => st.value?.memLimit || overview.value.memTotalBytes || 0)
const memBar = computed(() => (memLimit.value && st.value ? Math.min(100, (st.value.memUsage / memLimit.value) * 100) : 0))

function fmtDate(s) {
  if (!s || s.startsWith('0001')) return '—'
  const d = new Date(s)
  return Number.isNaN(d.getTime()) ? s : d.toLocaleString()
}

const RESTART_LABELS = {
  'no': 'Never',
  'always': 'Always',
  'unless-stopped': 'Unless stopped',
  'on-failure': 'On failure',
}

const details = computed(() => {
  const i = info.value
  if (!i) return null
  const host = i.HostConfig || {}
  const name = host.RestartPolicy?.Name || 'no'
  return {
    created: fmtDate(i.Created),
    restart: RESTART_LABELS[name] || name,
    nets: Object.entries(i.NetworkSettings?.Networks || {}).map(([n, v]) => ({ name: n, ip: v.IPAddress || '' })),
    mounts: (i.Mounts || []).map((m) => ({
      source: m.Type === 'volume' ? m.Name : m.Source,
      dest: m.Destination,
      ro: !m.RW,
    })),
  }
})
</script>

<template>
  <div class="dt">
    <div class="dt-head">
      <div class="item-icon"><Icon name="containers" :size="18" /></div>
      <div class="c-meta">
        <div class="c-title">
          <span class="dt-name">{{ c.name }}</span>
          <span class="pill" :class="containerStatus(c).cls"><i></i>{{ containerStatus(c).label }}</span>
          <button v-if="c.composeProject" class="badge compose clickable" title="Open project" @click="goProject">{{ c.composeProject }}</button>
        </div>
        <div class="c-sub">{{ c.image }} · {{ c.status }}</div>
      </div>
      <div class="item-actions">
        <button v-if="!running" class="prim-btn start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /><span>Start</span></button>
        <button v-else class="prim-btn stop" @click="runContainerAction(c, 'stop')"><Icon name="stop" :size="11" /><span>Stop</span></button>
        <ActionMenu :items="containerMenu(c)" />
      </div>
    </div>

    <!-- INFO: one panel, grouped rows -->
    <div v-if="tab === 'info'" class="dt-body">
      <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
      <div class="dt-scroll">
        <div v-if="infoError" class="empty-ok">{{ infoError }}</div>
        <div v-else class="card info-panel">
          <div class="ip-group">Status</div>
          <div class="ip-row"><span>State</span><em>{{ c.status }}</em></div>
          <div class="ip-row"><span>Image</span><em><code>{{ c.image }}</code></em></div>
          <div class="ip-row"><span>Created</span><em>{{ details ? details.created : '…' }}</em></div>
          <div class="ip-row"><span>Restart</span><em>{{ details ? details.restart : '…' }}</em></div>
          <template v-if="running">
            <div class="ip-row">
              <span>CPU</span>
              <em class="us-metric ip-metric">
                <div class="bar"><i class="cpu" :style="{ width: cpuBar + '%' }"></i></div>
                <span>{{ st ? st.cpuPercent.toFixed(1) + '%' : '…' }}</span>
              </em>
            </div>
            <div class="ip-row">
              <span>Memory</span>
              <em class="us-metric ip-metric">
                <div class="bar"><i class="mem" :style="{ width: memBar + '%' }"></i></div>
                <span>{{ st ? formatMem(st.memUsage) : '…' }}</span>
              </em>
            </div>
          </template>

          <div class="ip-group">Connections</div>
          <div class="ip-row">
            <span>Ports</span>
            <em class="ports">
              <template v-for="pl in portLinks(c)" :key="pl.label">
                <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
                <span v-else class="port muted">{{ pl.label }}</span>
              </template>
              <template v-if="!portLinks(c).length">—</template>
            </em>
          </div>
          <template v-if="details">
            <div v-for="n in details.nets" :key="n.name" class="ip-row"><span>Network</span><em>{{ n.name }} <code v-if="n.ip">{{ n.ip }}</code></em></div>
          </template>

          <template v-if="details && details.mounts.length">
            <div class="ip-group">Storage</div>
            <div v-for="m in details.mounts" :key="m.dest" class="ip-row">
              <span>Mount</span>
              <em><code>{{ m.source }}</code> <span class="muted">→</span> <code>{{ m.dest }}</code> <span v-if="m.ro" class="badge">read-only</span></em>
            </div>
          </template>
        </div>
      </div>
    </div>

    <!-- TERMINAL -->
    <div v-else-if="tab === 'terminal'" class="dt-body">
      <TerminalView v-if="running" :container-id="c.id" :active="active">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </TerminalView>
      <template v-else>
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok">Container is not running. Start it to open a terminal.</div>
      </template>
    </div>

    <!-- LOGS -->
    <div v-else-if="tab === 'logs'" class="dt-body">
      <LogViewer :sources="logSources" :active="active" :name="c.name">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </LogViewer>
    </div>
  </div>
</template>
