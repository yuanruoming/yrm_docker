<script setup>
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import { apiFetch } from '../../lib/api'
import {
  view, containersOf, projectStatus, containerStatus, portLinks, externalHint, SELF_HINT,
  composeMenu, runComposeAction, openEditCompose, openContainer, containerContextMenu,
} from './useDocker'

const props = defineProps({
  project: { type: Object, required: true },
  active: Boolean, // window open and this view shown
})

const TABS = [
  { key: 'overview', label: 'Overview' },
  { key: 'logs', label: 'Logs' },
  { key: 'yaml', label: 'YAML' },
  { key: 'terminal', label: 'Terminal' },
]

const tab = computed({
  get: () => view.value?.tab || 'overview',
  set: (v) => { if (view.value) view.value = { ...view.value, tab: v } },
})

const p = computed(() => props.project)
const running = computed(() => (p.value.running || 0) > 0)
const members = computed(() => containersOf(p.value))
const logSources = computed(() => members.value.map((c) => ({ id: c.id, label: c.composeService || c.name })))
const runningMembers = computed(() => members.value.filter((c) => c.state === 'running'))

// Logs: a service picked from the Overview list pre-filters the merged view.
const logFilter = ref(view.value?.service || '')

function showLogs(c) {
  logFilter.value = c.id
  tab.value = 'logs'
}

// Terminal: which service to open a shell in.
const termId = ref('')
watch(runningMembers, (list) => {
  if (!list.some((c) => c.id === termId.value)) termId.value = list[0]?.id || ''
}, { immediate: true })

function showTerminal(c) {
  termId.value = c.id
  tab.value = 'terminal'
}

// YAML (read-only here; editing uses the editor, only when stopped).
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

    <div class="seg dt-tabs">
      <button v-for="t in TABS" :key="t.key" :class="{ on: tab === t.key }" @click="tab = t.key">{{ t.label }}</button>
    </div>

    <!-- OVERVIEW: services -->
    <div v-if="tab === 'overview'" class="dt-body scroll">
      <div class="card svc-list">
        <div v-for="c in members" :key="c.id" class="svc-row" @contextmenu="containerContextMenu($event, c)">
          <span class="dot" :class="containerStatus(c).cls"></span>
          <div class="c-meta svc-meta" title="Open container" @click="openContainer(c, 'info')">
            <div class="sub-name">{{ c.composeService || c.name }} <span class="sub-dim">{{ c.name }}</span></div>
            <div class="c-sub">{{ c.image }} · {{ c.status }}</div>
          </div>
          <div class="ports">
            <template v-for="pl in portLinks(c)" :key="pl.label">
              <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
              <span v-else class="port muted">{{ pl.label }}</span>
            </template>
          </div>
          <button class="mini-btn" title="Logs" @click="showLogs(c)"><Icon name="logs" :size="14" /></button>
          <button class="mini-btn" title="Terminal" :disabled="c.state !== 'running'" @click="showTerminal(c)"><Icon name="terminal" :size="14" /></button>
        </div>
        <div v-if="!members.length" class="sub-empty">No containers yet. Click Start to create them.</div>
      </div>
    </div>

    <!-- LOGS: merged, prefixed by service -->
    <div v-else-if="tab === 'logs'" class="dt-body">
      <LogViewer v-if="logSources.length" :sources="logSources" :active="active" :initial-filter="logFilter" />
      <div v-else class="empty-ok">No containers yet. Start the project to see its logs.</div>
    </div>

    <!-- YAML -->
    <div v-else-if="tab === 'yaml'" class="dt-body">
      <template v-if="p.dir">
        <div class="dt-bar">
          <span class="muted dt-path">{{ p.dir }}/{{ p.file }}</span>
          <span class="dt-spacer"></span>
          <span v-if="running" class="muted dt-hint">Stop the project to edit</span>
          <button class="btn small" :disabled="running" @click="openEditCompose(p)"><Icon name="edit" :size="13" /><span>Edit</span></button>
        </div>
        <pre class="dt-yaml">{{ yamlLoading && !yaml ? 'Loading…' : (yamlError || yaml) }}</pre>
      </template>
      <div v-else class="empty-ok dt-msg">{{ externalHint(p) }}</div>
    </div>

    <!-- TERMINAL -->
    <div v-else-if="tab === 'terminal'" class="dt-body">
      <TerminalView v-if="termId" :container-id="termId" :active="active">
        <template #left>
          <select v-model="termId" class="text-in dt-select">
            <option v-for="c in runningMembers" :key="c.id" :value="c.id">{{ c.composeService || c.name }}</option>
          </select>
        </template>
      </TerminalView>
      <div v-else class="empty-ok">No running containers. Start the project first.</div>
    </div>
  </div>
</template>
