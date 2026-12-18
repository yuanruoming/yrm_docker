<script setup>
import { computed } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import DetailTabs from './DetailTabs.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import { useLiveStats } from './liveStats'
import { useContainerInfo } from './useContainerInfo'
import {
  view, overview, composeProjects, containerStatus, containerMenu, isSelf, runContainerAction, openProject,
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

const { c, error: infoError, portRows, details } = useContainerInfo(() => props.container, () => props.active && tab.value === 'info')
const running = computed(() => c.value.state === 'running')
const logSources = computed(() => [{ id: c.value.id, label: c.value.composeService || c.value.name }])

function goProject() {
  const p = composeProjects.value.find((x) => x.name.toLowerCase() === (c.value.composeProject || '').toLowerCase())
  if (p) openProject(p)
}

// ---- Info ----
const statsById = useLiveStats(() => props.active && tab.value === 'info' && running.value)
const st = computed(() => statsById.value[c.value.id] || null)

const cpuBar = computed(() => Math.min(100, (st.value?.cpuPercent || 0) / (overview.value.ncpu || 1)))
const memLimit = computed(() => st.value?.memLimit || overview.value.memTotalBytes || 0)
const memBar = computed(() => (memLimit.value && st.value ? Math.min(100, (st.value.memUsage / memLimit.value) * 100) : 0))

const hasConn = computed(() => portRows.value.length > 0 || details.value.nets.length > 0)
const hasStorage = computed(() => details.value.mounts.length > 0)
</script>

<template>
  <div class="dt">
    <div class="dt-head">
      <div class="item-icon"><Icon name="containers" :size="18" /></div>
      <div class="c-meta">
        <div class="c-title">
          <span class="dt-name">{{ c.name }}</span>
          <span class="pill" :class="containerStatus(c).cls"><i></i>{{ containerStatus(c).label }}</span>
          <button v-if="c.composeProject" class="badge compose clickable" @click="goProject">{{ c.composeProject }}</button>
        </div>
        <div class="c-sub">{{ c.image }} · {{ c.status }}</div>
      </div>
      <div class="item-actions">
        <template v-if="!isSelf(c)">
          <button v-if="!running" class="prim-btn start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /><span>Start</span></button>
          <button v-else class="prim-btn stop" @click="runContainerAction(c, 'stop')"><Icon name="stop" :size="11" /><span>Stop</span></button>
        </template>
        <ActionMenu :items="containerMenu(c)" />
      </div>
    </div>

    <!-- INFO -->
    <div v-if="tab === 'info'" class="dt-body">
      <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
      <div class="dt-scroll ip-host">
        <div v-if="infoError" class="empty-ok">{{ infoError }}</div>
        <!-- Status | Ports + Networks side by side; Storage (long paths) full width below. -->
        <div v-else class="ip-grid" :class="{ 'has-storage': hasStorage }">
          <div class="card info-panel" :class="{ 'ip-wide': !hasConn }">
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
          </div>
          <div v-if="hasConn" class="card info-panel">
            <template v-if="portRows.length">
              <div class="ip-group">Ports</div>
              <table class="ip-table">
                <thead><tr><th>Host</th><th>Container</th><th>Protocol</th></tr></thead>
                <tbody>
                  <tr v-for="r in portRows" :key="r.key">
                    <td>
                      <a v-if="r.href" class="port" :href="r.href" target="_blank" rel="noopener">{{ r.host }}<Icon name="link" :size="10" /></a>
                      <span v-else :class="{ muted: r.host === '—' }">{{ r.host }}</span>
                    </td>
                    <td>{{ r.container }}</td>
                    <td class="muted">{{ r.proto }}</td>
                  </tr>
                </tbody>
              </table>
            </template>
            <template v-if="details && details.nets.length">
              <div class="ip-group">Networks</div>
              <table class="ip-table">
                <thead><tr><th>Network</th><th>IP</th></tr></thead>
                <tbody>
                  <tr v-for="n in details.nets" :key="n.name"><td>{{ n.name }}</td><td>{{ n.ip || '—' }}</td></tr>
                </tbody>
              </table>
            </template>
          </div>
          <div v-if="hasStorage" class="card info-panel ip-wide">
            <template v-if="details && details.mounts.length">
              <div class="ip-group">Storage</div>
              <table class="ip-table">
                <thead><tr><th>Host</th><th>Container</th><th>Mode</th></tr></thead>
                <tbody>
                  <tr v-for="m in details.mounts" :key="m.dest">
                    <td class="path">{{ m.source }}</td>
                    <td class="path">{{ m.dest }}</td>
                    <td :class="m.ro ? '' : 'muted'">{{ m.ro ? 'ro' : 'rw' }}</td>
                  </tr>
                </tbody>
              </table>
            </template>
          </div>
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
