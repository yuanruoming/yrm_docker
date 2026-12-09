<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import LiveChart from '../LiveChart.vue'
import {
  overview, containers, composeProjects, images, loading, defaultComposeRoot,
  disk, diskError, diskTotal, DISK_KINDS, loadDiskUsage, openCleanup,
  formatBytes, formatMem, runContainerAction, containerContextMenu, openContainer,
} from './useDocker'

// active: the Overview is the visible page (window open + this tab, no detail view).
const props = defineProps({ active: Boolean })
const emit = defineEmits(['go'])

// ---- Health ----
function exitCode(c) {
  const m = /Exited \((-?\d+)\)/.exec(c.status || '')
  return m ? Number(m[1]) : null
}

function isAbnormal(c) {
  if (c.state === 'dead' || c.state === 'restarting') return true
  if (/\(unhealthy\)/.test(c.status || '')) return true
  return c.state === 'exited' && (exitCode(c) ?? 0) !== 0
}

const health = computed(() => {
  const list = containers.value
  const abnormal = list.filter(isAbnormal)
  const stopped = list.filter((c) => c.state !== 'running' && !isAbnormal(c))
  const running = list.filter((c) => c.state === 'running').length
  let level = 'ok'
  let title = 'Healthy'
  let detail = list.length ? 'All containers are running.' : 'No containers yet.'
  if (abnormal.length) {
    level = 'bad'
    title = 'Needs attention'
    detail = `${abnormal.length} container${abnormal.length > 1 ? 's' : ''} crashed or unhealthy.`
  } else if (stopped.length) {
    level = 'warn'
    title = 'Mostly healthy'
    detail = `${stopped.length} container${stopped.length > 1 ? 's are' : ' is'} stopped.`
  }
  return { level, title, detail, abnormal, stopped, running, total: list.length }
})

const healthIssues = computed(() => [...health.value.abnormal, ...health.value.stopped])

function issueText(c) {
  if (/\(unhealthy\)/.test(c.status || '')) return 'Unhealthy'
  if (c.state === 'restarting') return 'Restarting repeatedly'
  if (c.state === 'dead') return 'Dead'
  const code = exitCode(c)
  if (code !== null && code !== 0) return `Crashed (exit code ${code})`
  if (c.state === 'created') return 'Created, never started'
  return 'Stopped'
}

const projectSummary = computed(() => {
  const list = composeProjects.value
  return { total: list.length, running: list.filter((p) => (p.running || 0) > 0).length }
})

const imagesSize = computed(() => images.value.reduce((sum, i) => sum + (i.size || 0), 0))

// ---- Live usage (Server-Sent Events while visible) ----
const stats = ref([])
const statsLoaded = ref(false)
const sortKey = ref('cpu') // click a column header to sort

const HOST_WINDOW = 120 // one sample per second, last 2 minutes
const hostCpu = ref([])
const hostMem = ref([])
const hostNow = ref({ cpu: 0, memUsed: 0, memTotal: 0 })

const sortedStats = computed(() => {
  const list = [...stats.value]
  if (sortKey.value === 'mem') list.sort((a, b) => b.memUsage - a.memUsage)
  else if (sortKey.value === 'name') list.sort((a, b) => a.name.localeCompare(b.name))
  else list.sort((a, b) => b.cpuPercent - a.cpuPercent)
  return list
})

const containerTotals = computed(() => {
  let cpu = 0
  let mem = 0
  for (const st of stats.value) {
    cpu += st.cpuPercent || 0
    mem += st.memUsage || 0
  }
  return { cpu, mem }
})

function pushSample(listRef, v) {
  const next = listRef.value.length >= HOST_WINDOW ? listRef.value.slice(1) : listRef.value.slice()
  next.push(v)
  listRef.value = next
}

let source = null

function startStats() {
  stopStats()
  source = new EventSource('/api/docker/stats/stream')
  source.addEventListener('host', (ev) => {
    const d = JSON.parse(ev.data)
    hostNow.value = { cpu: d.cpu ?? hostNow.value.cpu, memUsed: d.memUsed || 0, memTotal: d.memTotal || 0 }
    if (d.cpu !== undefined) pushSample(hostCpu, d.cpu)
    if (d.memTotal) pushSample(hostMem, (d.memUsed / d.memTotal) * 100)
  })
  source.addEventListener('containers', (ev) => {
    stats.value = JSON.parse(ev.data) || []
    statsLoaded.value = true
  })
}

function stopStats() {
  if (source) source.close()
  source = null
}

watch(() => props.active, (on) => {
  if (on) {
    startStats()
    loadDiskUsage() // slow-ish, so only on entering the page
  } else {
    stopStats()
  }
}, { immediate: true })

onUnmounted(stopStats)

function cpuBar(st) {
  return Math.min(100, st.cpuPercent / (overview.value.ncpu || 1))
}

function memBar(st) {
  const limit = st.memLimit || overview.value.memTotalBytes || 0
  return limit ? Math.min(100, (st.memUsage / limit) * 100) : 0
}

function openStat(st) {
  const c = containers.value.find((x) => x.id === st.id)
  if (c) openContainer(c, 'logs')
}

// ---- Storage donut ----
const diskSegments = computed(() => {
  const total = diskTotal.value.size
  if (!disk.value || !total) return []
  let start = 0
  const out = []
  for (const k of DISK_KINDS) {
    const pct = ((disk.value[k.key]?.size || 0) / total) * 100
    if (pct <= 0) continue
    out.push({ key: k.key, color: k.color, pct, start })
    start += pct
  }
  return out
})
</script>

<template>
  <div class="ov-page">
    <div v-if="!overview.available && !loading" class="offline-box">
      <h3>Docker Engine Unavailable</h3>
      <p>{{ overview.error || 'Cannot connect to Docker daemon' }}</p>
      <button class="btn small" @click="emit('go', 'settings')">Configure Source in Settings</button>
    </div>
    <template v-else>
      <!-- Status banner -->
      <section class="ov-banner" :class="health.level">
        <div class="bn-main">
          <div class="bn-badge"><Icon :name="health.level === 'ok' ? 'check' : 'alert'" :size="22" :stroke="2.4" /></div>
          <div class="bn-text">
            <div class="bn-title">{{ health.title }}</div>
            <div class="bn-detail">{{ health.detail }}</div>
          </div>
        </div>
        <div v-if="healthIssues.length" class="bn-issues">
          <div v-for="c in healthIssues" :key="c.id" class="bn-issue" @contextmenu="containerContextMenu($event, c)">
            <span class="dot" :class="isAbnormal(c) ? 'bad' : 'stopped'"></span>
            <span class="bn-name">{{ c.name }}</span>
            <span class="bn-why">{{ issueText(c) }}</span>
            <button class="mini-btn" title="Logs" @click="openContainer(c, 'logs')"><Icon name="logs" :size="14" /></button>
            <button class="mini-btn" title="Start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /></button>
          </div>
        </div>
      </section>

      <!-- Key numbers -->
      <div class="ov-kpis">
        <button class="kpi" @click="emit('go', 'compose')">
          <span class="kpi-icon"><Icon name="compose" :size="17" /></span>
          <span class="kpi-num">{{ projectSummary.running }}<small> / {{ projectSummary.total }}</small></span>
          <span class="kpi-lbl">Projects running</span>
        </button>
        <button class="kpi" @click="emit('go', 'containers')">
          <span class="kpi-icon"><Icon name="containers" :size="17" /></span>
          <span class="kpi-num">{{ health.running }}<small> / {{ health.total }}</small></span>
          <span class="kpi-lbl">Containers running</span>
        </button>
        <button class="kpi" @click="emit('go', 'images')">
          <span class="kpi-icon"><Icon name="images" :size="17" /></span>
          <span class="kpi-num">{{ images.length }}</span>
          <span class="kpi-lbl">Images · {{ formatBytes(imagesSize) }}</span>
        </button>
        <button class="kpi" @click="openCleanup">
          <span class="kpi-icon"><Icon name="disk" :size="17" /></span>
          <span class="kpi-num">{{ disk ? formatBytes(diskTotal.size) : '…' }}</span>
          <span class="kpi-lbl">{{ disk && diskTotal.reclaimable ? formatBytes(diskTotal.reclaimable) + ' can be freed' : 'Docker disk usage' }}</span>
        </button>
      </div>

      <div class="ov-grid">
        <!-- Resource usage -->
        <section class="ov-card usage">
          <h3 class="ov-h">Resource Usage</h3>
          <div class="us-totals">
            <div class="us-total">
              <div class="us-total-top"><span>Host CPU</span><b>{{ hostNow.cpu.toFixed(1) }}%</b></div>
              <div class="us-chart"><LiveChart :values="hostCpu" :capacity="HOST_WINDOW" color="#60a5fa" /></div>
              <div class="us-total-sub">{{ overview.ncpu || 0 }} cores · containers {{ containerTotals.cpu.toFixed(1) }}%</div>
            </div>
            <div class="us-total">
              <div class="us-total-top">
                <span>Host Memory</span>
                <b>{{ formatMem(hostNow.memUsed) }}<small> / {{ formatBytes(hostNow.memTotal) }}</small></b>
              </div>
              <div class="us-chart"><LiveChart :values="hostMem" :capacity="HOST_WINDOW" color="#a78bfa" /></div>
              <div class="us-total-sub">{{ hostNow.memTotal ? Math.round((hostNow.memUsed / hostNow.memTotal) * 100) : 0 }}% used · containers {{ formatMem(containerTotals.mem) }}</div>
            </div>
          </div>
          <div class="us-list">
            <div class="us-row us-cols">
              <button :class="{ on: sortKey === 'name' }" @click="sortKey = 'name'">Container<i v-if="sortKey === 'name'">↓</i></button>
              <button :class="{ on: sortKey === 'cpu' }" @click="sortKey = 'cpu'">CPU<i v-if="sortKey === 'cpu'">↓</i></button>
              <button :class="{ on: sortKey === 'mem' }" @click="sortKey = 'mem'">Memory<i v-if="sortKey === 'mem'">↓</i></button>
            </div>
            <div class="us-scroll">
              <div v-for="st in sortedStats" :key="st.id" class="us-row clickable" title="Open container" @click="openStat(st)">
                <div class="us-name">
                  <span class="dot running"></span>
                  <span class="c-name">{{ st.name }}</span>
                  <span v-if="st.project" class="us-proj">{{ st.project }}</span>
                </div>
                <div class="us-metric">
                  <div class="bar"><i class="cpu" :style="{ width: cpuBar(st) + '%' }"></i></div>
                  <span>{{ st.cpuPercent.toFixed(1) }}%</span>
                </div>
                <div class="us-metric">
                  <div class="bar"><i class="mem" :style="{ width: memBar(st) + '%' }"></i></div>
                  <span>{{ formatMem(st.memUsage) }}</span>
                </div>
              </div>
              <div v-if="!sortedStats.length" class="empty-ok us-empty">
                {{ statsLoaded ? 'No running containers.' : 'Collecting usage…' }}
              </div>
            </div>
          </div>
        </section>

        <div class="ov-side">
          <!-- Storage -->
          <section class="ov-card storage">
            <div class="st-head">
              <h3 class="ov-h">Storage</h3>
              <button class="btn small" :disabled="!disk" @click="openCleanup"><Icon name="broom" :size="13" /><span>Clean Up</span></button>
            </div>
            <div v-if="!disk" class="st-empty">{{ diskError || 'Calculating…' }}</div>
            <template v-else>
              <div class="st-body">
                <div class="st-donut">
                  <svg viewBox="0 0 42 42" aria-hidden="true">
                    <circle cx="21" cy="21" r="15.915" fill="none" stroke="rgba(255,255,255,0.07)" stroke-width="5" />
                    <circle
                      v-for="seg in diskSegments"
                      :key="seg.key"
                      cx="21" cy="21" r="15.915"
                      fill="none"
                      :stroke="seg.color"
                      stroke-width="5"
                      :stroke-dasharray="`${seg.pct} ${100 - seg.pct}`"
                      :stroke-dashoffset="25 - seg.start"
                    />
                  </svg>
                  <div class="st-donut-label">
                    <b>{{ formatBytes(diskTotal.size) }}</b>
                    <span>used</span>
                  </div>
                </div>
                <div class="st-rows">
                  <div v-for="k in DISK_KINDS" :key="k.key" class="st-row">
                    <span class="st-swatch" :style="{ background: k.color }"></span>
                    <span class="st-name">{{ k.label }} <em>{{ disk[k.key].count }}</em></span>
                    <b>{{ formatBytes(disk[k.key].size) }}</b>
                  </div>
                </div>
              </div>
              <div class="st-free">
                <template v-if="diskTotal.reclaimable"><b>{{ formatBytes(diskTotal.reclaimable) }}</b> can be freed</template>
                <template v-else>Nothing to clean up</template>
              </div>
            </template>
          </section>

          <!-- Engine -->
          <section class="ov-card engine">
            <h3 class="ov-h">Engine</h3>
            <dl class="eng-list">
              <div><dt>Docker</dt><dd>{{ overview.serverVersion || '—' }}</dd></div>
              <div><dt>System</dt><dd>{{ overview.operatingSystem || '—' }}</dd></div>
              <div><dt>Hardware</dt><dd>{{ overview.ncpu || 0 }} cores · {{ formatBytes(overview.memTotalBytes) }} · {{ overview.architecture || '—' }}</dd></div>
              <div><dt>Compose root</dt><dd><code>{{ defaultComposeRoot }}</code></dd></div>
            </dl>
          </section>
        </div>
      </div>
    </template>
  </div>
</template>
