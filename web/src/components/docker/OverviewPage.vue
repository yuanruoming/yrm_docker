<script setup>
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import LiveChart from '../LiveChart.vue'
import { openMenuForAnchor } from '../../lib/menu'
import { useLiveStats, statsById, hostNow, hostCpu, hostMem, HOST_WINDOW } from './liveStats'
import {
  overview, containers, composeProjects, images, loading, defaultComposeRoot,
  disk, diskError, diskTotal, DISK_KINDS, loadDiskUsage, openCleanup,
  formatBytes, formatMem, runContainerAction, containerContextMenu, openContainer, openProject,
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

// Several problems: list them in a menu so the banner keeps one fixed height.
const viewBtn = ref(null)
function openIssues() {
  const items = []
  for (const c of healthIssues.value) {
    items.push({ label: `${c.name} — ${issueText(c)}`, icon: isAbnormal(c) ? 'alert' : 'stop', action: () => openContainer(c, 'logs') })
  }
  const stopped = healthIssues.value
  items.push({ sep: true }, { label: 'Start All', icon: 'play', action: () => stopped.forEach((c) => runContainerAction(c, 'start')) })
  openMenuForAnchor(viewBtn.value, items)
}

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

// ---- Live usage (shared stream, cached between visits) ----
// One row per Compose project (its running containers added up) and one per container
// outside any project. Rows come from the container list, which is already loaded, so
// they are there at once; the numbers fill in when the stream answers.
const sortKey = ref('cpu') // click a column header to sort

useLiveStats(() => props.active)

const usageRows = computed(() => {
  const byKey = new Map()
  for (const c of containers.value) {
    if (c.state !== 'running') continue
    const proj = (c.composeProject || '').toLowerCase()
    const key = proj ? `p:${proj}` : `c:${c.id}`
    let row = byKey.get(key)
    if (!row) {
      row = { key, name: proj || c.name, project: proj, container: proj ? null : c, count: 0, cpu: 0, mem: 0, has: false }
      byKey.set(key, row)
    }
    row.count++
    const st = statsById.value[c.id]
    if (st) {
      row.cpu += st.cpuPercent || 0
      row.mem += st.memUsage || 0
      row.has = true
    }
  }
  const list = [...byKey.values()]
  if (sortKey.value === 'mem') list.sort((a, b) => b.mem - a.mem || a.name.localeCompare(b.name))
  else if (sortKey.value === 'name') list.sort((a, b) => a.name.localeCompare(b.name))
  else list.sort((a, b) => b.cpu - a.cpu || a.name.localeCompare(b.name))
  return list
})

const containerTotals = computed(() => {
  let cpu = 0
  let mem = 0
  for (const r of usageRows.value) {
    cpu += r.cpu
    mem += r.mem
  }
  return { cpu, mem }
})

watch(() => props.active, (on) => {
  if (on) loadDiskUsage() // slow-ish, so only on entering the page
}, { immediate: true })

function cpuBar(r) {
  return Math.min(100, r.cpu / (overview.value.ncpu || 1))
}

function memBar(r) {
  const total = hostNow.value.memTotal || overview.value.memTotalBytes || 0
  return total ? Math.min(100, (r.mem / total) * 100) : 0
}

function openRow(r) {
  if (r.container) {
    openContainer(r.container)
    return
  }
  const p = composeProjects.value.find((x) => x.name.toLowerCase() === r.project)
  if (p) openProject(p)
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
        <div class="bn-badge"><Icon :name="health.level === 'ok' ? 'check' : 'alert'" :size="20" :stroke="2.4" /></div>
        <div class="bn-text">
          <div class="bn-title">{{ health.title }}</div>
          <div v-if="healthIssues.length === 1" class="bn-detail" @contextmenu="containerContextMenu($event, healthIssues[0])">
            <b>{{ healthIssues[0].name }}</b> · {{ issueText(healthIssues[0]) }}
          </div>
          <div v-else class="bn-detail">{{ health.detail }}</div>
        </div>
        <div class="bn-actions">
          <template v-if="healthIssues.length === 1">
            <button class="btn small" @click="openContainer(healthIssues[0], 'logs')"><Icon name="logs" :size="13" /><span>Logs</span></button>
            <button class="btn small" @click="runContainerAction(healthIssues[0], 'start')"><Icon name="play" :size="11" /><span>Start</span></button>
          </template>
          <button v-else-if="healthIssues.length > 1" ref="viewBtn" class="btn small" @click="openIssues">
            <span>View</span><Icon name="chevron" :size="13" />
          </button>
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
              <button :class="{ on: sortKey === 'name' }" @click="sortKey = 'name'">Name</button>
              <button :class="{ on: sortKey === 'cpu' }" @click="sortKey = 'cpu'">CPU</button>
              <button :class="{ on: sortKey === 'mem' }" @click="sortKey = 'mem'">Memory</button>
            </div>
            <div class="us-scroll">
              <div v-for="r in usageRows" :key="r.key" class="us-row clickable" @click="openRow(r)">
                <div class="us-name">
                  <Icon :name="r.project ? 'compose' : 'containers'" :size="14" class="us-kind" />
                  <span class="c-name">{{ r.name }}</span>
                  <span v-if="r.project && r.count > 1" class="us-proj">{{ r.count }} containers</span>
                </div>
                <div class="us-metric">
                  <div class="bar"><i class="cpu" :style="{ width: cpuBar(r) + '%' }"></i></div>
                  <span>{{ r.has ? r.cpu.toFixed(1) + '%' : '—' }}</span>
                </div>
                <div class="us-metric">
                  <div class="bar"><i class="mem" :style="{ width: memBar(r) + '%' }"></i></div>
                  <span>{{ r.has ? formatMem(r.mem) : '—' }}</span>
                </div>
              </div>
              <div v-if="!usageRows.length" class="empty-ok us-empty">No running containers.</div>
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
