<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import DetailTabs from './DetailTabs.vue'
import LogViewer from './LogViewer.vue'
import TerminalView from './TerminalView.vue'
import EnvEditor from './EnvEditor.vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { toast } from '../../lib/toast'
import { useLiveStats } from './liveStats'
import {
  view, loadData, containersOf, projectStatus, containerStatus, portLinks, externalHint, SELF_HINT,
  composeMenu, runComposeAction, runServiceAction, openContainer, containerContextMenu, formatMem,
  allRunning, checkPending, pendingOf, setLeaveGuard, clearLeaveGuard, addToHomeItem, updatesOf,
} from './useDocker'
import { openContextMenu } from '../../lib/menu'

const props = defineProps({
  project: { type: Object, required: true },
  active: Boolean, // window open and this view shown
})

const TABS = [
  { key: 'info', label: 'Info' },
  { key: 'yaml', label: 'YAML' },
  { key: 'env', label: '.env' },
  { key: 'terminal', label: 'Terminal' },
  { key: 'logs', label: 'Logs' },
]

const p = computed(() => props.project)
const running = computed(() => (p.value.running || 0) > 0)
const members = computed(() => containersOf(p.value))
const logSources = computed(() => members.value.map((c) => ({ id: c.id, label: c.composeService || c.name })))
const runningMembers = computed(() => members.value.filter((c) => c.state === 'running'))
const changed = computed(() => pendingOf(p.value))
const updates = computed(() => updatesOf(p.value))
const updateHint = computed(() => {
  const list = updates.value.join(', ')
  if (!p.value.dir) return `New image for ${list}. Update it from its own folder.`
  if (!p.value.running) return `New image for ${list}. Start the project to update it.`
  return `New image for ${list}. Click to update.`
})

// ---- YAML editing (inline) ----
const yaml = ref('')
const yamlError = ref('')
const yamlLoading = ref(false)
const editing = ref(false)
const draft = ref('')
const saving = ref(false)
const editorRef = ref(null)
const dirty = computed(() => editing.value && draft.value !== yaml.value)

const envRef = ref(null)

async function confirmDiscard() {
  if (envRef.value && !(await envRef.value.confirmLeave())) return false
  if (!dirty.value) return true
  const ok = await confirmDialog({
    title: 'Discard changes?',
    message: 'Your edits to the compose file have not been saved.',
    confirmText: 'Discard',
    danger: true,
  })
  if (ok) editing.value = false
  return ok
}

setLeaveGuard(confirmDiscard)
onUnmounted(() => clearLeaveGuard(confirmDiscard))

const tab = computed({
  get: () => (TABS.some((t) => t.key === view.value?.tab) ? view.value.tab : 'info'),
  set: async (v) => {
    if (v === tab.value || !view.value) return
    if (!(await confirmDiscard())) return
    editing.value = false
    view.value = { ...view.value, tab: v }
  },
})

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
  if (t === 'yaml' && on && !editing.value) loadYaml()
}, { immediate: true })

async function startEdit() {
  draft.value = yaml.value
  editing.value = true
  await nextTick()
  editorRef.value?.focus()
}

function cancelEdit() {
  editing.value = false
}

async function saveYaml() {
  if (saving.value) return
  saving.value = true
  try {
    await apiFetch('/api/docker/compose/save', {
      method: 'POST',
      body: JSON.stringify({ dir: p.value.dir, filename: p.value.file, content: draft.value, mode: 'save' }),
    })
    yaml.value = draft.value
    editing.value = false
    await checkPending(p.value)
    if (running.value && changed.value.length) toast.success('Saved. Use Build in the ••• menu to apply the changes.')
    else toast.success('Compose file saved.')
    loadData()
  } catch (e) {
    toast.error(`Could not save: ${e.message}`)
  } finally {
    saving.value = false
  }
}

// .env saved: same follow-up as a YAML save (Build badge if it changes running services).
async function onEnvSaved() {
  await checkPending(p.value)
  if (running.value && changed.value.length) toast.success('.env saved. Use Build in the ••• menu to apply it.')
  else toast.success('.env saved.')
}

function onEditorKey(e) {
  if (e.key === 'Tab') {
    e.preventDefault()
    const el = e.target
    const { selectionStart: a, selectionEnd: b } = el
    draft.value = draft.value.slice(0, a) + '  ' + draft.value.slice(b)
    nextTick(() => { el.selectionStart = el.selectionEnd = a + 2 })
  } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    saveYaml()
  }
}

// ---- unapplied YAML changes (badge on •••) ----
const hashKey = computed(() => members.value.map((c) => c.id + ':' + (c.composeConfigHash || '')).join(','))
watch(() => [props.active, hashKey.value], ([on]) => { if (on) checkPending(p.value) }, { immediate: true })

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

function serviceMenu(ev, c) {
  const on = c.state === 'running'
  openContextMenu(ev, [
    on
      ? { label: 'Stop', icon: 'stop', action: () => runServiceAction(p.value, c, 'stop') }
      : { label: 'Start', icon: 'play', action: () => runServiceAction(p.value, c, 'up') },
    { label: 'Restart', icon: 'restart', disabled: !on, hint: 'Service is not running.', action: () => runServiceAction(p.value, c, 'restart') },
    { sep: true },
    { label: 'Terminal', icon: 'terminal', disabled: !on, hint: 'Service is not running.', action: () => showTerminal(c) },
    { label: 'Logs', icon: 'logs', action: () => showLogs(c) },
    { label: 'Open Container', icon: 'containers', action: () => openContainer(c) },
    { sep: true },
    addToHomeItem(c),
  ])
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
          <button
            v-if="changed.length"
            class="pill partial pill-btn"
            :title="`YAML changed for ${changed.join(', ')}. Click to build.`"
            @click="runComposeAction(p, 'build')"
          ><Icon name="build" :size="11" />Changes not applied</button>
          <button
            v-if="updates.length"
            class="pill update pill-btn"
            :disabled="!p.dir || !p.running"
            :title="updateHint"
            @click="runComposeAction(p, 'update')"
          ><Icon name="update" :size="11" />Update available</button>
        </div>
        <div class="c-sub">{{ p.dir ? `${p.dir}/${p.file}` : (p.configFiles || 'Compose file not mounted in yrm_docker') }}</div>
      </div>
      <div class="item-actions">
        <button v-if="!allRunning(p)" class="prim-btn start" :disabled="p.self" :title="p.self ? SELF_HINT : ''" @click="runComposeAction(p, 'up')">
          <Icon name="play" :size="12" /><span>Start</span>
        </button>
        <button v-else class="prim-btn stop" :disabled="p.self" :title="p.self ? SELF_HINT : ''" @click="runComposeAction(p, 'stop')">
          <Icon name="stop" :size="11" /><span>Stop</span>
        </button>
        <ActionMenu :items="composeMenu(p, true)" :dot="changed.length > 0" />
      </div>
    </div>

    <!-- INFO -->
    <div v-if="tab === 'info'" class="dt-body">
      <div class="dt-bar">
        <DetailTabs v-model="tab" :tabs="TABS" />
        <span class="dt-spacer"></span>
        <span class="pj-line">
          <b>{{ p.running || 0 }}</b> of {{ members.length }} running
          <template v-if="totals.has"> · CPU <b>{{ totals.cpu.toFixed(1) }}%</b> · Memory <b>{{ formatMem(totals.mem) }}</b></template>
        </span>
      </div>
      <div class="dt-scroll">
        <div class="card svc-table">
          <div class="svc-row svc-headrow">
            <span></span><span>Service</span><span>Status</span><span>Image</span><span>Ports</span><span class="num">CPU</span><span class="num">Memory</span><span></span>
          </div>
          <div v-for="c in members" :key="c.id" class="svc-row" @contextmenu="serviceMenu($event, c)">
            <span class="dot" :class="containerStatus(c).cls"></span>
            <button class="svc-name" @click="openContainer(c)">{{ c.composeService || c.name }}</button>
            <span class="svc-cell">{{ c.status }}</span>
            <span class="svc-cell muted svc-img" :title="c.image"><span>{{ c.image }}</span><span v-if="c.updateAvailable" class="pill update">Update</span></span>
            <span class="ports">
              <template v-for="pl in portLinks(c)" :key="pl.label">
                <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
                <span v-else class="port muted">{{ pl.label }}</span>
              </template>
              <span v-if="!portLinks(c).length" class="muted">—</span>
            </span>
            <span class="num">{{ stats[c.id] ? stats[c.id].cpuPercent.toFixed(1) + '%' : '—' }}</span>
            <span class="num">{{ stats[c.id] ? formatMem(stats[c.id].memUsage) : '—' }}</span>
            <span class="svc-acts">
              <button v-if="c.state === 'running'" class="mini-btn" title="Stop service" @click="runServiceAction(p, c, 'stop')"><Icon name="stop" :size="11" /></button>
              <button v-else class="mini-btn" title="Start service" @click="runServiceAction(p, c, 'up')"><Icon name="play" :size="11" /></button>
              <button class="mini-btn" title="Terminal" :disabled="c.state !== 'running'" @click="showTerminal(c)"><Icon name="terminal" :size="14" /></button>
              <button class="mini-btn" title="Logs" @click="showLogs(c)"><Icon name="logs" :size="14" /></button>
            </span>
          </div>
          <div v-if="!members.length" class="sub-empty">No containers yet. Click Start to create them.</div>
        </div>
      </div>
    </div>

    <!-- YAML -->
    <div v-else-if="tab === 'yaml'" class="dt-body">
      <div class="dt-bar">
        <DetailTabs v-model="tab" :tabs="TABS" />
        <span class="dt-spacer"></span>
        <template v-if="p.dir">
          <template v-if="editing">
            <span class="muted dt-hint">{{ dirty ? 'Unsaved changes' : 'Editing' }}</span>
            <button class="btn small" @click="cancelEdit">Cancel</button>
            <button class="btn small primary" :disabled="saving || !dirty" @click="saveYaml">{{ saving ? 'Saving…' : 'Save' }}</button>
          </template>
          <button v-else class="btn small" :disabled="yamlLoading || !!yamlError" @click="startEdit"><Icon name="edit" :size="13" /><span>Edit</span></button>
        </template>
      </div>
      <template v-if="p.dir">
        <textarea
          v-if="editing"
          ref="editorRef"
          v-model="draft"
          class="dt-yaml dt-yaml-edit"
          spellcheck="false"
          autocomplete="off"
          @keydown="onEditorKey"
        ></textarea>
        <pre v-else class="dt-yaml">{{ yamlLoading && !yaml ? 'Loading…' : (yamlError || yaml) }}</pre>
      </template>
      <div v-else class="empty-ok dt-msg">{{ externalHint(p) }}</div>
    </div>

    <!-- .ENV -->
    <template v-else-if="tab === 'env'">
      <EnvEditor v-if="p.dir" ref="envRef" :dir="p.dir" :active="active" @saved="onEnvSaved">
        <template #left><DetailTabs v-model="tab" :tabs="TABS" /></template>
      </EnvEditor>
      <div v-else class="dt-body">
        <div class="dt-bar"><DetailTabs v-model="tab" :tabs="TABS" /></div>
        <div class="empty-ok dt-msg">{{ externalHint(p) }}</div>
      </div>
    </template>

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
