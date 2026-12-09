<script setup>
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import { apiFetch } from '../../lib/api'
import {
  view, composeProjects, containerStatus, portLinks, containerMenu, runContainerAction, openProject,
} from './useDocker'

const props = defineProps({
  container: { type: Object, required: true },
  active: Boolean,
})

const TABS = [
  { key: 'logs', label: 'Logs' },
  { key: 'terminal', label: 'Terminal' },
  { key: 'info', label: 'Info' },
]

const tab = computed({
  get: () => view.value?.tab || 'logs',
  set: (v) => { if (view.value) view.value = { ...view.value, tab: v } },
})

const c = computed(() => props.container)
const running = computed(() => c.value.state === 'running')
const logSources = computed(() => [{ id: c.value.id, label: c.value.composeService || c.value.name }])

function goProject() {
  const p = composeProjects.value.find((x) => x.name.toLowerCase() === (c.value.composeProject || '').toLowerCase())
  if (p) openProject(p)
}

// ---- Info (docker inspect, summarized) ----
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

function fmtDate(s) {
  if (!s || s.startsWith('0001')) return '—'
  const d = new Date(s)
  return Number.isNaN(d.getTime()) ? s : d.toLocaleString()
}

const details = computed(() => {
  const i = info.value
  if (!i) return null
  const cfg = i.Config || {}
  const host = i.HostConfig || {}
  const st = i.State || {}
  const nets = Object.entries(i.NetworkSettings?.Networks || {}).map(([name, n]) => ({ name, ip: n.IPAddress || '' }))
  const mounts = (i.Mounts || []).map((m) => ({
    source: m.Type === 'volume' ? m.Name : m.Source,
    dest: m.Destination,
    type: m.Type,
    rw: m.RW,
  }))
  const restart = host.RestartPolicy?.Name || 'no'
  return {
    image: cfg.Image || c.value.image,
    created: fmtDate(i.Created),
    started: fmtDate(st.StartedAt),
    finished: !st.Running ? fmtDate(st.FinishedAt) : '',
    exitCode: !st.Running ? st.ExitCode : null,
    restart,
    command: [...(cfg.Entrypoint || []), ...(cfg.Cmd || [])].join(' '),
    workdir: cfg.WorkingDir || '',
    nets,
    mounts,
    env: cfg.Env || [],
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
      <div class="ports">
        <template v-for="pl in portLinks(c)" :key="pl.label">
          <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
          <span v-else class="port muted">{{ pl.label }}</span>
        </template>
      </div>
      <div class="item-actions">
        <button v-if="!running" class="prim-btn start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /><span>Start</span></button>
        <button v-else class="prim-btn stop" @click="runContainerAction(c, 'stop')"><Icon name="stop" :size="11" /><span>Stop</span></button>
        <ActionMenu :items="containerMenu(c)" />
      </div>
    </div>

    <div class="seg dt-tabs">
      <button v-for="t in TABS" :key="t.key" :class="{ on: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <div v-if="tab === 'logs'" class="dt-body">
      <LogViewer :sources="logSources" :active="active" />
    </div>

    <div v-else-if="tab === 'terminal'" class="dt-body">
      <TerminalView v-if="running" :container-id="c.id" :active="active" />
      <div v-else class="empty-ok">Container is not running. Start it to open a terminal.</div>
    </div>

    <div v-else-if="tab === 'info'" class="dt-body scroll">
      <div v-if="infoError" class="empty-ok">{{ infoError }}</div>
      <div v-else-if="!details" class="empty-ok">Loading…</div>
      <div v-else class="info-grid">
        <section class="card info-card">
          <h4>General</h4>
          <dl class="kv">
            <div><dt>Image</dt><dd><code>{{ details.image }}</code></dd></div>
            <div><dt>Created</dt><dd>{{ details.created }}</dd></div>
            <div><dt>Started</dt><dd>{{ details.started }}</dd></div>
            <div v-if="details.finished"><dt>Stopped</dt><dd>{{ details.finished }} · exit code {{ details.exitCode }}</dd></div>
            <div><dt>Restart policy</dt><dd>{{ details.restart }}</dd></div>
            <div v-if="details.command"><dt>Command</dt><dd><code>{{ details.command }}</code></dd></div>
            <div v-if="details.workdir"><dt>Working dir</dt><dd><code>{{ details.workdir }}</code></dd></div>
          </dl>
        </section>

        <section class="card info-card">
          <h4>Networks</h4>
          <dl class="kv">
            <div v-for="n in details.nets" :key="n.name"><dt>{{ n.name }}</dt><dd><code>{{ n.ip || '—' }}</code></dd></div>
            <div v-if="!details.nets.length"><dt>—</dt><dd>Not attached</dd></div>
          </dl>
        </section>

        <section class="card info-card wide">
          <h4>Mounts</h4>
          <div v-if="!details.mounts.length" class="muted info-empty">No mounts.</div>
          <div v-for="m in details.mounts" :key="m.dest" class="mount-row">
            <span class="badge">{{ m.type }}</span>
            <code class="mount-src">{{ m.source }}</code>
            <span class="muted">→</span>
            <code>{{ m.dest }}</code>
            <span v-if="!m.rw" class="badge">read-only</span>
          </div>
        </section>

        <section class="card info-card wide">
          <h4>Environment <span class="muted">{{ details.env.length }}</span></h4>
          <pre class="env-box">{{ details.env.join('\n') || 'None' }}</pre>
        </section>
      </div>
    </div>
  </div>
</template>
