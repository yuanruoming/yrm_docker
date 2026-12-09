<script setup>
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import { toast } from '../lib/toast'
import { openContextMenu } from '../lib/menu'
import LogDrawer from './LogDrawer.vue'
import TerminalDrawer from './TerminalDrawer.vue'
import ComposeEditorModal from './ComposeEditorModal.vue'
import TaskProgressModal from './TaskProgressModal.vue'
import ActionMenu from './ActionMenu.vue'
import Icon from './Icon.vue'
import WindowShell from './WindowShell.vue'
import BaseModal from './BaseModal.vue'
import LiveChart from './LiveChart.vue'
import FolderPickerModal from './FolderPickerModal.vue'

const props = defineProps({
  open: Boolean,
})

const emit = defineEmits(['close'])

const tab = ref('overview')
const loading = ref(false)

// Overview & Containers
const overview = ref({ available: false })
const containers = ref([])
const query = ref('')

// Compose
const composeProjects = ref([])
const defaultComposeRoot = ref('/docker')
const dockerHostInput = ref('unix:///var/run/docker.sock')
const stackRoots = ref([])
const showComposeEditor = ref(false)
const composeEditorIsNew = ref(true)
const editingComposeDir = ref('')
const showDefaultRootPicker = ref(false)

// Images & Network
const images = ref([])
const showPullModal = ref(false)
const pullImageRef = ref('')
const pulling = ref(false)
const networks = ref([])
const occupiedPorts = ref([])

// Drawers
const activeLogContainer = ref(null)
const showLogs = ref(false)
const activeTermContainer = ref(null)
const showTerm = ref(false)

const NAV = [
  { key: 'overview', label: 'Overview', icon: 'overview' },
  { key: 'compose', label: 'Compose', icon: 'compose' },
  { key: 'containers', label: 'Containers', icon: 'containers' },
  { key: 'images', label: 'Images', icon: 'images' },
  { key: 'network', label: 'Network', icon: 'network' },
]

const NAV_BOTTOM = [{ key: 'settings', label: 'Settings', icon: 'settings' }]
const tabTitle = computed(() => tab.value.charAt(0).toUpperCase() + tab.value.slice(1))

const filteredCompose = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return composeProjects.value
  return composeProjects.value.filter((p) =>
    p.name.toLowerCase().includes(q) || (p.dir || '').toLowerCase().includes(q)
  )
})

const filteredContainers = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return containers.value
  return containers.value.filter((c) =>
    c.name.toLowerCase().includes(q) ||
    c.image.toLowerCase().includes(q) ||
    (c.composeProject || '').toLowerCase().includes(q)
  )
})

const filteredImages = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return images.value
  return images.value.filter((img) =>
    img.repoTags.some((t) => t.toLowerCase().includes(q)) || img.shortId.toLowerCase().includes(q)
  )
})

function formatBytes(bytes) {
  if (!bytes) return '0 MB'
  const gb = bytes / (1024 * 1024 * 1024)
  if (gb >= 1) return gb.toFixed(2) + ' GB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}


async function loadData() {
  loading.value = true
  try {
    const [ov, comp, cfg] = await Promise.all([
      apiFetch('/api/docker/overview'),
      apiFetch('/api/docker/compose/projects'),
      apiFetch('/api/docker/compose/settings'),
    ])
    overview.value = ov.overview || { available: false }
    composeProjects.value = comp.projects || []
    defaultComposeRoot.value = cfg.defaultRoot || comp.defaultRoot || '/docker'
    dockerHostInput.value = cfg.dockerHost || 'unix:///var/run/docker.sock'
    stackRoots.value = cfg.roots || ['/docker']

    if (overview.value.available) {
      const [ct, imgs, nets] = await Promise.all([
        apiFetch('/api/docker/containers'),
        apiFetch('/api/docker/images'),
        apiFetch('/api/docker/networks'),
      ])
      containers.value = ct.containers || []
      images.value = imgs.images || []
      networks.value = nets.networks || []
      occupiedPorts.value = nets.ports || []
    } else {
      containers.value = []
      images.value = []
      networks.value = []
      occupiedPorts.value = []
    }
  } catch (e) {
    toast.error(e.message || 'Failed to load Docker state')
  } finally {
    loading.value = false
  }
}

async function runContainerAction(c, action) {
  if (action === 'remove' && !(await confirmDialog({
    title: 'Delete container?',
    message: `"${c.name}" will be removed. This cannot be undone.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/docker/containers/${encodeURIComponent(c.id)}/${action}`, { method: 'POST' })
    const done = { start: 'started', stop: 'stopped', restart: 'restarted', remove: 'deleted' }[action] || 'done'
    toast.success(`${c.name} ${done}`)
    await loadData()
  } catch (e) {
    toast.error(e.message || `Action ${action} failed`)
  }
}

function openLogs(c) {
  activeLogContainer.value = c
  showLogs.value = true
}

function openTerminal(c) {
  activeTermContainer.value = c
  showTerm.value = true
}

function openComposeTerminal(p) {
  const match = containers.value.find(
    (c) => (c.composeProject || '').toLowerCase() === p.name.toLowerCase() && c.state === 'running'
  )
  if (!match) {
    toast.error(`No running container in "${p.name}"`)
    return
  }
  openTerminal(match)
}

function openNewCompose() {
  composeEditorIsNew.value = true
  editingComposeDir.value = ''
  showComposeEditor.value = true
}

function openEditCompose(p) {
  composeEditorIsNew.value = false
  editingComposeDir.value = p.dir
  showComposeEditor.value = true
}

// ---- Compose task runner (progress modal instead of raw log drawer) ----
const COMPOSE_TASKS = {
  up: {
    title: 'Start project',
    steps: [{ label: 'Preparing images', match: /Pull|Build/i }, { label: 'Starting containers', match: /Creat|Start|Running|Recreat/i }],
    done: 'Project is up and running.',
  },
  build: {
    title: 'Build & start project',
    steps: [{ label: 'Building images', match: /Build|#\d/i }, { label: 'Starting containers', match: /Creat|Start|Running|Recreat/i }],
    done: 'Images built and containers started.',
  },
  stop: { title: 'Stop project', steps: [{ label: 'Stopping containers' }], done: 'All containers stopped.' },
  restart: { title: 'Restart project', steps: [{ label: 'Restarting containers' }], done: 'All containers restarted.' },
  pull: { title: 'Pull images', steps: [{ label: 'Pulling images' }], done: null },
  update: {
    title: 'Update project',
    steps: [{ label: 'Pulling new images' }, { label: 'Recreating containers', match: /\$ docker compose up/ }],
    done: null,
  },
  'ext-start': { title: 'Start project', steps: [{ label: 'Starting containers' }], done: 'All containers started.' },
  'ext-stop': { title: 'Stop project', steps: [{ label: 'Stopping containers' }], done: 'All containers stopped.' },
  'ext-restart': { title: 'Restart project', steps: [{ label: 'Restarting containers' }], done: 'All containers restarted.' },
  down: {
    title: 'Shut down project',
    steps: [{ label: 'Stopping containers', match: /Stop/i }, { label: 'Removing containers & networks', match: /Remov/i }],
    done: 'Project stopped and removed.',
  },
}

// Each run gets its own reactive task object, so several can run in the background.
const IDLE_TASK = { open: false, title: '', subtitle: '', steps: [], running: false, ok: null, summary: '', output: '' }
const task = shallowRef(IDLE_TASK)

function taskLabel(t) {
  return t.subtitle ? `${t.title} · ${t.subtitle}` : t.title
}

function newTask(fields) {
  const prev = task.value
  if (prev !== IDLE_TASK && prev.open && prev.running) hideTask()
  const t = reactive({ open: true, running: true, ok: null, summary: '', output: '', progressToast: 0, ...fields })
  task.value = t
  return t
}

// Close the window; a running task keeps going with a progress toast.
function hideTask() {
  const t = task.value
  t.open = false
  if (t.running && !t.progressToast) {
    t.progressToast = toast.progress(`${taskLabel(t)}…`, { onClick: () => showTask(t) })
  }
}

function showTask(t) {
  if (t.progressToast) toast.dismiss(t.progressToast)
  t.progressToast = 0
  t.open = true
  task.value = t
}

function finishTask(t) {
  t.running = false
  if (t.progressToast) toast.dismiss(t.progressToast)
  t.progressToast = 0
  if (t.open && task.value === t) return
  const first = (t.summary || '').split('\n')[0]
  if (t.ok) toast.success(`${taskLabel(t)}: ${first}`)
  else toast.error(`${taskLabel(t)} failed. ${first}`, { action: { label: 'View details', fn: () => showTask(t) } })
}

function summarizeError(out) {
  const lines = out.split('\n').map((l) => l.trim()).filter(Boolean)
  const useful = lines.filter((l) => !/^\[error\] exit status/i.test(l) && !/^\$ docker compose/.test(l))
  const errs = useful.filter((l) => /error|failed|denied|not found|no such|invalid/i.test(l))
  const pick = (errs.length ? errs : useful).slice(-3)
  return pick.join('\n') || 'The command failed.'
}

function summarizePull(out) {
  return /Download complete|Pull complete|Downloaded newer/i.test(out)
    ? 'New images downloaded. Stop and start the project to use them.'
    : 'All images are already up to date.'
}

function summarizeUpdate(out) {
  const m = /\[result\] updated: (.+)/.exec(out)
  return m ? `Updated to the latest image: ${m[1].trim()}.` : 'Already up to date. Nothing changed.'
}

async function streamTask(kind, subtitle, url, body) {
  const def = COMPOSE_TASKS[kind] || { title: kind, steps: [{ label: 'Running' }], done: 'Done.' }
  const matchers = def.steps.map((st) => st.match || null)
  const t = newTask({
    title: def.title,
    subtitle,
    steps: def.steps.map((st, i) => ({ label: st.label, state: i === 0 ? 'active' : 'pending' })),
  })
  const advance = () => {
    let reached = 0
    matchers.forEach((m, i) => { if (i > 0 && m && m.test(t.output)) reached = i })
    t.steps.forEach((st, i) => {
      if (i < reached) st.state = 'done'
      else if (i === reached) st.state = 'active'
    })
  }

  let ok = false
  try {
    const csrf = await getCsrfHeader()
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify(body),
    })
    if (!res.ok) {
      let msg = `Request failed (${res.status})`
      try { msg = (await res.json()).error || msg } catch { /* not JSON */ }
      throw new Error(msg)
    }
    const reader = res.body?.getReader()
    const decoder = new TextDecoder()
    while (reader) {
      const { done, value } = await reader.read()
      if (done) break
      t.output += decoder.decode(value, { stream: true })
      advance()
    }
    ok = /\n\[done\]\s*$/.test(t.output)
  } catch (e) {
    t.output += `\n[error] ${e.message}\n`
  }
  t.steps.forEach((st) => {
    if (ok) st.state = 'done'
    else if (st.state === 'active') st.state = 'error'
  })
  if (!ok && !t.steps.some((st) => st.state === 'error')) {
    t.steps[t.steps.length - 1].state = 'error'
  }
  t.ok = ok
  t.summary = !ok
    ? summarizeError(t.output)
    : kind === 'pull' ? summarizePull(t.output)
      : kind === 'update' ? summarizeUpdate(t.output)
        : def.done
  finishTask(t)
  await loadData()
}

async function getCsrfHeader() {
  const me = await apiFetch('/api/auth/me')
  return me.csrfToken || ''
}

async function handleComposeSaved({ dir, filename, content, mode }) {
  showComposeEditor.value = false
  if (mode === 'save') {
    try {
      await apiFetch('/api/docker/compose/save', {
        method: 'POST',
        body: JSON.stringify({ dir, filename, content, mode: 'save' }),
      })
      toast.success('Compose file saved')
      await loadData()
    } catch (e) {
      toast.error(e.message || 'Save failed')
    }
    return
  }
  await streamTask(mode, dir, '/api/docker/compose/save', { dir, filename, content, mode })
}

async function runComposeAction(p, action) {
  if (!p.dir) {
    // External project: compose file not mounted, act on containers via the Engine API.
    const map = { up: 'start', stop: 'stop', restart: 'restart' }
    if (!map[action]) return
    await streamTask(`ext-${map[action]}`, p.name, '/api/docker/compose/external-action', { project: p.name, action: map[action] })
    return
  }
  if (action === 'update' && p.self) {
    await selfUpdate(p)
    return
  }
  if (action === 'down' && !(await confirmDialog({
    title: 'Shut down project?',
    message: `"${p.name}" will be stopped and its containers and networks removed (docker compose down).`,
    confirmText: 'Down',
    danger: true,
  }))) return
  await streamTask(action, p.name, '/api/docker/compose/action', { dir: p.dir, filename: p.file, action, project: p.name })
}

// ---- Self-update: a helper container pulls + recreates yrm_home, we poll until it is back ----
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function selfUpdate(p) {
  if (!(await confirmDialog({
    title: 'Update yrm_home?',
    message: 'yrm_home will download the latest image and restart itself. This page reconnects automatically.',
    confirmText: 'Update',
  }))) return

  const t = newTask({
    title: 'Update yrm_home',
    subtitle: p.name,
    steps: [
      { label: 'Pulling new image', state: 'active' },
      { label: 'Restarting yrm_home', state: 'pending' },
      { label: 'Reconnecting', state: 'pending' },
    ],
  })
  const setStep = (idx) => t.steps.forEach((st, i) => { st.state = i < idx ? 'done' : i === idx ? 'active' : 'pending' })
  const succeed = (msg) => {
    t.steps.forEach((x) => { x.state = 'done' })
    t.ok = true
    t.summary = msg
    finishTask(t)
  }
  const fail = (msg) => {
    t.steps.forEach((st) => { if (st.state === 'active') st.state = 'error' })
    t.ok = false
    t.summary = msg
    finishTask(t)
  }

  let startBoot = ''
  try {
    const res = await apiFetch('/api/docker/compose/self-update', {
      method: 'POST',
      body: JSON.stringify({ dir: p.dir, filename: p.file }),
    })
    startBoot = res.bootId
  } catch (e) {
    fail(e.message || 'Failed to start the update.')
    return
  }

  const deadline = Date.now() + 10 * 60 * 1000
  while (Date.now() < deadline) {
    await sleep(2000)
    let st
    try {
      st = await apiFetch('/api/docker/compose/self-update')
    } catch {
      setStep(2) // server is down: the container is being recreated
      continue
    }
    t.output = st.log || ''
    if (st.bootId !== startBoot) {
      succeed('yrm_home was updated and restarted. Reloading the page…')
      setTimeout(() => window.location.reload(), 2500)
      return
    }
    if (st.finished) {
      if (st.ok) succeed('Already up to date. Nothing changed.')
      else fail(summarizeError(st.log || ''))
      return
    }
    if (/\$ docker compose up/.test(t.output)) setStep(1)
  }
  fail('Timed out waiting for yrm_home to come back. Check `docker logs` on the host.')
}

// ---- Compose / container list helpers ----
const expanded = ref({})

function projectKey(p) {
  return p.name + '|' + (p.dir || '')
}

function toggleExpand(p) {
  const k = projectKey(p)
  expanded.value = { ...expanded.value, [k]: !expanded.value[k] }
}

function containersOf(p) {
  const name = p.name.toLowerCase()
  return containers.value
    .filter((c) => (c.composeProject || '').toLowerCase() === name)
    .sort((a, b) => (a.composeService || a.name).localeCompare(b.composeService || b.name))
}

function projectStatus(p) {
  if (!p.total) return { cls: 'stopped', label: 'Not created' }
  if (p.status === 'running') return { cls: 'running', label: 'Running' }
  if (p.status === 'partial') return { cls: 'partial', label: 'Partial' }
  return { cls: 'stopped', label: 'Stopped' }
}

function containerStatus(c) {
  const map = { running: 'Running', exited: 'Stopped', created: 'Created', paused: 'Paused', restarting: 'Restarting', dead: 'Dead', removing: 'Removing' }
  const cls = c.state === 'running' ? 'running' : (c.state === 'restarting' || c.state === 'paused') ? 'partial' : 'stopped'
  return { cls, label: map[c.state] || c.state }
}

// "8080→80/tcp" → { label: '8080', href: 'http://<host>:8080' }; unpublished ports have no link.
function portLinks(c) {
  return (c.ports || []).map((p) => {
    const m = /^(\d+)→(\d+)\/(\w+)$/.exec(p)
    if (!m) return { label: p, href: '' }
    const href = m[3] === 'tcp' ? `${window.location.protocol}//${window.location.hostname}:${m[1]}` : ''
    return { label: `${m[1]}→${m[2]}`, href, title: p }
  })
}

const SELF_HINT = 'This is yrm_home itself. Use Update instead.'

function externalHint(p) {
  return p.configFiles
    ? `Compose file is on the host at ${p.configFiles}. Mount that folder into yrm_home to manage it here.`
    : 'Compose file is outside the mounted stack roots. Mount its folder into yrm_home to manage it here.'
}

function primaryHint(p) {
  if (p.self) return SELF_HINT
  return p.running ? 'Stop' : 'Start'
}

function composeMenu(p) {
  const ext = !p.dir
  const running = (p.running || 0) > 0
  const extHint = externalHint(p)
  return [
    {
      label: 'Update',
      icon: 'update',
      disabled: ext || !running,
      hint: ext ? extHint : 'Start the project first.',
      action: () => runComposeAction(p, 'update'),
    },
    {
      label: 'Edit YAML',
      icon: 'edit',
      disabled: ext || running,
      hint: ext ? extHint : 'Stop the project before editing its compose file.',
      action: () => openEditCompose(p),
    },
    {
      label: 'Restart',
      icon: 'restart',
      disabled: p.self || !running,
      hint: p.self ? SELF_HINT : 'Project is not running.',
      action: () => runComposeAction(p, 'restart'),
    },
    {
      label: 'Pull Images',
      icon: 'pull',
      disabled: ext,
      hint: extHint,
      action: () => runComposeAction(p, 'pull'),
    },
    {
      label: 'Terminal',
      icon: 'terminal',
      disabled: !running,
      hint: 'Project is not running.',
      action: () => openComposeTerminal(p),
    },
    {
      label: 'Down',
      icon: 'power',
      danger: true,
      disabled: ext || p.self || !p.total,
      hint: ext ? extHint : p.self ? SELF_HINT : 'Project has no containers.',
      action: () => runComposeAction(p, 'down'),
    },
  ]
}

function containerMenu(c) {
  const running = c.state === 'running'
  return [
    { label: 'Restart', icon: 'restart', disabled: !running, hint: 'Container is not running.', action: () => runContainerAction(c, 'restart') },
    { label: 'Logs', icon: 'logs', action: () => openLogs(c) },
    { label: 'Terminal', icon: 'terminal', disabled: !running, hint: 'Container is not running.', action: () => openTerminal(c) },
    { sep: true },
    { label: 'Delete', icon: 'trash', danger: true, action: () => runContainerAction(c, 'remove') },
  ]
}

// Right-click menus: same items as •••, plus the primary Start/Stop action on top.
function composeContextMenu(ev, p) {
  const running = (p.running || 0) > 0
  openContextMenu(ev, [
    running
      ? { label: 'Stop', icon: 'stop', disabled: p.self, hint: SELF_HINT, action: () => runComposeAction(p, 'stop') }
      : { label: 'Start', icon: 'play', disabled: p.self, hint: SELF_HINT, action: () => runComposeAction(p, 'up') },
    { sep: true },
    ...composeMenu(p),
  ])
}

function containerContextMenu(ev, c) {
  const running = c.state === 'running'
  openContextMenu(ev, [
    running
      ? { label: 'Stop', icon: 'stop', action: () => runContainerAction(c, 'stop') }
      : { label: 'Start', icon: 'play', action: () => runContainerAction(c, 'start') },
    { sep: true },
    ...containerMenu(c),
  ])
}

function imageMenu(img) {
  return [{ label: 'Delete', icon: 'trash', danger: true, action: () => removeImage(img) }]
}

function imageContextMenu(ev, img) {
  openContextMenu(ev, imageMenu(img))
}

const imagesHeaderMenu = computed(() => [
  { label: 'Prune Dangling Images', icon: 'trash', action: pruneImages },
  { label: 'Clean Up Disk…', icon: 'trash', action: openCleanup },
])

async function saveDockerSettings(newRoot) {
  try {
    const data = await apiFetch('/api/docker/compose/settings', {
      method: 'PUT',
      body: JSON.stringify({
        defaultRoot: newRoot ?? defaultComposeRoot.value,
        dockerHost: dockerHostInput.value,
      }),
    })
    defaultComposeRoot.value = data.defaultRoot
    dockerHostInput.value = data.dockerHost
    toast.success('Settings saved')
    await loadData()
  } catch (e) {
    toast.error(e.message)
  }
}

function onDefaultRootPicked(path) {
  showDefaultRootPicker.value = false
  saveDockerSettings(path)
}

async function pullImage() {
  const ref = pullImageRef.value.trim()
  if (!ref) return
  pulling.value = true
  try {
    await apiFetch('/api/docker/images/pull', {
      method: 'POST',
      body: JSON.stringify({ image: ref }),
    })
    pullImageRef.value = ''
    showPullModal.value = false
    toast.success('Image pulled')
    await loadData()
  } catch (e) {
    toast.error(e.message || 'Pull failed')
  } finally {
    pulling.value = false
  }
}

async function removeImage(img) {
  if (!(await confirmDialog({
    title: 'Delete image?',
    message: `"${img.repoTags[0]}" will be removed from this host.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/docker/images/${encodeURIComponent(img.id)}`, { method: 'DELETE' })
    await loadData()
  } catch (e) {
    toast.error(e.message)
  }
}

async function pruneImages() {
  if (!(await confirmDialog({
    title: 'Prune dangling images?',
    message: 'All unused dangling (<none>) images will be removed.',
    confirmText: 'Prune',
    danger: true,
  }))) return
  try {
    await apiFetch('/api/docker/images/prune', { method: 'POST' })
    toast.success('Pruned unused images')
    await loadData()
  } catch (e) {
    toast.error(e.message)
  }
}

function switchTab(next) {
  tab.value = next
  query.value = ''
}

// The window is only hidden when closed, so tab / search / expanded cards survive.
watch(() => props.open, (val) => {
  if (val) {
    loadData()
  } else {
    // Drawers sit outside the window: don't leave them floating over other windows.
    showLogs.value = false
    showTerm.value = false
  }
})

// ---- Overview: health, engine info, live resource usage ----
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

const stats = ref([])
const statsSort = ref('cpu')
const statsLoaded = ref(false)

// Host usage, one sample per second, last 2 minutes.
const HOST_WINDOW = 120
const hostCpu = ref([])
const hostMem = ref([])
const hostNow = ref({ cpu: 0, memUsed: 0, memTotal: 0 })

const sortedStats = computed(() => {
  const list = [...stats.value]
  if (statsSort.value === 'mem') list.sort((a, b) => b.memUsage - a.memUsage)
  else list.sort((a, b) => b.cpuPercent - a.cpuPercent)
  return list
})

function pushSample(listRef, v) {
  const next = listRef.value.length >= HOST_WINDOW ? listRef.value.slice(1) : listRef.value.slice()
  next.push(v)
  listRef.value = next
}

// Live usage comes as Server-Sent Events, only while the Overview is visible.
let statsSource = null

function startStats() {
  stopStats()
  statsSource = new EventSource('/api/docker/stats/stream')
  statsSource.addEventListener('host', (ev) => {
    const d = JSON.parse(ev.data)
    hostNow.value = { cpu: d.cpu ?? hostNow.value.cpu, memUsed: d.memUsed || 0, memTotal: d.memTotal || 0 }
    if (d.cpu !== undefined) pushSample(hostCpu, d.cpu)
    if (d.memTotal) pushSample(hostMem, (d.memUsed / d.memTotal) * 100)
  })
  statsSource.addEventListener('containers', (ev) => {
    stats.value = JSON.parse(ev.data) || []
    statsLoaded.value = true
  })
}

function stopStats() {
  if (statsSource) statsSource.close()
  statsSource = null
}

watch(() => props.open && tab.value === 'overview', (active) => {
  if (active) startStats()
  else stopStats()
}, { immediate: true })

onUnmounted(stopStats)

function cpuBar(st) {
  const cores = overview.value.ncpu || 1
  return Math.min(100, st.cpuPercent / cores)
}

function memBar(st) {
  const limit = st.memLimit || overview.value.memTotalBytes || 0
  return limit ? Math.min(100, (st.memUsage / limit) * 100) : 0
}

function formatMem(bytes) {
  if (!bytes) return '0 MB'
  const mb = bytes / (1024 * 1024)
  return mb >= 1024 ? (mb / 1024).toFixed(2) + ' GB' : mb.toFixed(mb < 10 ? 1 : 0) + ' MB'
}

const usageTotals = computed(() => {
  let cpu = 0
  let mem = 0
  for (const st of stats.value) {
    cpu += st.cpuPercent || 0
    mem += st.memUsage || 0
  }
  const cores = overview.value.ncpu || 1
  const memTotal = overview.value.memTotalBytes || 0
  return {
    cpu,
    cpuOfHost: Math.min(100, cpu / cores),
    mem,
    memTotal,
    memOfHost: memTotal ? Math.min(100, (mem / memTotal) * 100) : 0,
  }
})

// ---- Overview: storage (docker system df) + cleanup ----
const disk = ref(null)
const diskLoading = ref(false)
const diskError = ref('')

const DISK_KINDS = [
  { key: 'images', label: 'Images', icon: 'images', color: '#60a5fa', prune: 'images', pruneLabel: 'Unused images', hint: 'Not used by any container' },
  { key: 'containers', label: 'Containers', icon: 'containers', color: '#a78bfa', prune: 'containers', pruneLabel: 'Stopped containers', hint: 'Their writable layers' },
  { key: 'volumes', label: 'Volumes', icon: 'compose', color: '#2dd4bf', prune: 'volumes', pruneLabel: 'Unused volumes', hint: 'Deletes the data stored in them', risky: true },
  { key: 'buildCache', label: 'Build Cache', icon: 'pull', color: '#f59e0b', prune: 'buildcache', pruneLabel: 'Build cache', hint: 'Rebuilt automatically when needed' },
]

const diskTotal = computed(() => {
  if (!disk.value) return { size: 0, reclaimable: 0 }
  let size = 0
  let reclaimable = 0
  for (const k of DISK_KINDS) {
    size += disk.value[k.key]?.size || 0
    reclaimable += disk.value[k.key]?.reclaimable || 0
  }
  return { size, reclaimable }
})

// Donut slices (percent of total; start is the cumulative offset).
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

async function loadDiskUsage() {
  if (diskLoading.value) return
  diskLoading.value = true
  diskError.value = ''
  try {
    disk.value = await apiFetch('/api/docker/disk-usage')
  } catch (e) {
    diskError.value = e.message || 'Failed to read disk usage'
  } finally {
    diskLoading.value = false
  }
}

// Disk usage is slow-ish to compute, so it loads when Overview opens, not on a timer.
watch(() => props.open && tab.value === 'overview', (active) => {
  if (active) loadDiskUsage()
}, { immediate: true })

const showCleanup = ref(false)
const cleaning = ref(false)
const cleanupSel = reactive({ containers: true, images: true, buildcache: true, volumes: false })

const cleanupTotal = computed(() => {
  if (!disk.value) return 0
  return DISK_KINDS.reduce((sum, k) => sum + (cleanupSel[k.prune] ? disk.value[k.key]?.reclaimable || 0 : 0), 0)
})

function openCleanup() {
  Object.assign(cleanupSel, { containers: true, images: true, buildcache: true, volumes: false })
  showCleanup.value = true
  loadDiskUsage()
}

async function runCleanup() {
  const targets = Object.keys(cleanupSel).filter((k) => cleanupSel[k])
  if (!targets.length) return
  if (cleanupSel.volumes && !(await confirmDialog({
    title: 'Delete unused volumes?',
    message: 'Data stored in volumes that no container uses will be deleted permanently.',
    confirmText: 'Delete Volumes',
    danger: true,
  }))) return
  cleaning.value = true
  try {
    const res = await apiFetch('/api/docker/cleanup', { method: 'POST', body: JSON.stringify({ targets }) })
    showCleanup.value = false
    if (res.errors?.length) toast.error(`Freed ${formatBytes(res.reclaimed)}, but some steps failed: ${res.errors.join('; ')}`)
    else toast.success(`Clean up finished · freed ${formatBytes(res.reclaimed)}`)
  } catch (e) {
    toast.error(e.message || 'Clean up failed')
  } finally {
    cleaning.value = false
    loadDiskUsage()
    loadData()
  }
}

// ---- Network: networks list + ports ----
const netSub = ref('networks')
const netExpanded = ref({})
const showNewNetwork = ref(false)
const creatingNetwork = ref(false)
const netForm = reactive({ name: '', subnet: '', gateway: '', internal: false })

const filteredNetworks = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return networks.value
  return networks.value.filter((n) =>
    n.name.toLowerCase().includes(q) ||
    (n.subnet || '').includes(q) ||
    n.containers.some((c) => c.name.toLowerCase().includes(q))
  )
})

const filteredPorts = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return occupiedPorts.value
  return occupiedPorts.value.filter((p) =>
    String(p.hostPort).includes(q) || p.container.toLowerCase().includes(q) || (p.project || '').toLowerCase().includes(q)
  )
})

function toggleNet(n) {
  netExpanded.value = { ...netExpanded.value, [n.id]: !netExpanded.value[n.id] }
}

function portHref(p) {
  return p.protocol === 'tcp' ? `${window.location.protocol}//${window.location.hostname}:${p.hostPort}` : ''
}

function networkMenu(n) {
  const inUse = n.containers.length > 0
  return [
    {
      label: 'Delete',
      icon: 'trash',
      danger: true,
      disabled: n.system || inUse,
      hint: n.system ? 'Built-in networks cannot be deleted.' : 'Network is in use. Remove its containers first.',
      action: () => removeNetwork(n),
    },
  ]
}

function openNewNetwork() {
  Object.assign(netForm, { name: '', subnet: '', gateway: '', internal: false })
  showNewNetwork.value = true
}

async function createNetwork() {
  if (creatingNetwork.value) return
  creatingNetwork.value = true
  try {
    await apiFetch('/api/docker/networks', {
      method: 'POST',
      body: JSON.stringify({ ...netForm, name: netForm.name.trim(), driver: 'bridge' }),
    })
    showNewNetwork.value = false
    toast.success(`Network ${netForm.name.trim()} created`)
    await loadData()
  } catch (e) {
    toast.error(e.message || 'Failed to create network')
  } finally {
    creatingNetwork.value = false
  }
}

async function removeNetwork(n) {
  if (!(await confirmDialog({
    title: 'Delete network?',
    message: `"${n.name}" will be removed.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/docker/networks/${encodeURIComponent(n.id)}`, { method: 'DELETE' })
    toast.success(`Network ${n.name} deleted`)
    await loadData()
  } catch (e) {
    toast.error(e.message || 'Failed to delete network')
  }
}
</script>

<template>
  <WindowShell
    :open="open"
    logo="docker"
    title="Docker"
    :nav="NAV"
    :nav-bottom="NAV_BOTTOM"
    :active="tab"
    :heading="tabTitle"
    @select="switchTab"
    @close="emit('close')"
  >
    <template #actions>

            <input
              v-if="tab === 'compose' || tab === 'containers' || tab === 'images' || tab === 'network'"
              v-model="query"
              class="text-in head-search"
              placeholder="Search..."
            />

            <button v-if="tab !== 'settings'" class="btn small" :disabled="loading" @click="loadData">
              {{ loading ? 'Loading...' : 'Refresh' }}
            </button>

            <button v-if="tab === 'network' && netSub === 'networks'" class="btn primary small" @click="openNewNetwork">
              + New Network
            </button>

            <button v-if="tab === 'compose'" class="btn primary small" @click="openNewCompose">
              + New Compose
            </button>

            <template v-if="tab === 'images'">
              <ActionMenu :items="imagesHeaderMenu" />
              <button class="btn primary small" @click="showPullModal = true"><Icon name="plus" :size="13" /><span>Add Image</span></button>
            </template>

    </template>

          <!-- OVERVIEW -->
          <div v-if="tab === 'overview'" class="ov-page">
            <div v-if="!overview.available && !loading" class="offline-box">
              <h3>Docker Engine Unavailable</h3>
              <p>{{ overview.error || 'Cannot connect to Docker daemon' }}</p>
              <button class="btn small" @click="switchTab('settings')">Configure Source in Settings</button>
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
                  <div
                    v-for="c in healthIssues"
                    :key="c.id"
                    class="bn-issue"
                    @contextmenu="containerContextMenu($event, c)"
                  >
                    <span class="dot" :class="isAbnormal(c) ? 'bad' : 'stopped'"></span>
                    <span class="bn-name">{{ c.name }}</span>
                    <span class="bn-why">{{ issueText(c) }}</span>
                    <button class="mini-btn" title="Logs" @click="openLogs(c)"><Icon name="logs" :size="14" /></button>
                    <button class="mini-btn" title="Start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /></button>
                  </div>
                </div>
              </section>

              <!-- Key numbers -->
              <div class="ov-kpis">
                <button class="kpi" @click="switchTab('compose')">
                  <span class="kpi-icon"><Icon name="compose" :size="17" /></span>
                  <span class="kpi-num">{{ projectSummary.running }}<small> / {{ projectSummary.total }}</small></span>
                  <span class="kpi-lbl">Projects running</span>
                </button>
                <button class="kpi" @click="switchTab('containers')">
                  <span class="kpi-icon"><Icon name="containers" :size="17" /></span>
                  <span class="kpi-num">{{ health.running }}<small> / {{ health.total }}</small></span>
                  <span class="kpi-lbl">Containers running</span>
                </button>
                <button class="kpi" @click="switchTab('images')">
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
                  <div class="us-head">
                    <h3 class="ov-h">Resource Usage <span class="us-live">live</span></h3>
                    <div class="seg">
                      <button :class="{ on: statsSort === 'cpu' }" @click="statsSort = 'cpu'">CPU</button>
                      <button :class="{ on: statsSort === 'mem' }" @click="statsSort = 'mem'">Memory</button>
                    </div>
                  </div>
                  <div class="us-totals">
                    <div class="us-total">
                      <div class="us-total-top">
                        <span>Host CPU</span>
                        <b>{{ hostNow.cpu.toFixed(1) }}%</b>
                      </div>
                      <div class="us-chart"><LiveChart :values="hostCpu" :capacity="HOST_WINDOW" color="#60a5fa" /></div>
                      <div class="us-total-sub">{{ overview.ncpu || 0 }} cores · containers {{ usageTotals.cpu.toFixed(1) }}%</div>
                    </div>
                    <div class="us-total">
                      <div class="us-total-top">
                        <span>Host Memory</span>
                        <b>{{ formatMem(hostNow.memUsed) }}<small> / {{ formatBytes(hostNow.memTotal) }}</small></b>
                      </div>
                      <div class="us-chart"><LiveChart :values="hostMem" :capacity="HOST_WINDOW" color="#a78bfa" /></div>
                      <div class="us-total-sub">{{ hostNow.memTotal ? Math.round((hostNow.memUsed / hostNow.memTotal) * 100) : 0 }}% used · containers {{ formatMem(usageTotals.mem) }}</div>
                    </div>
                  </div>
                  <div class="us-list">
                    <div class="us-row us-cols">
                      <span>Container</span><span>CPU</span><span>Memory</span>
                    </div>
                    <div class="us-scroll">
                      <div v-for="st in sortedStats" :key="st.id" class="us-row">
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

          <!-- COMPOSE -->
          <div v-else-if="tab === 'compose'" class="ct-page">
            <div class="card-list">
              <div
                v-for="p in filteredCompose"
                :key="projectKey(p)"
                class="item-card"
                :class="{ open: expanded[projectKey(p)] }"
              >
                <div class="item-main" @click="toggleExpand(p)" @contextmenu="composeContextMenu($event, p)">
                  <Icon name="chevron" :size="15" class="chev" />
                  <div class="item-icon"><Icon name="compose" :size="17" /></div>
                  <div class="c-meta">
                    <div class="c-title">
                      <span class="c-name">{{ p.name }}</span>
                      <span class="pill" :class="projectStatus(p).cls">
                        <i></i>{{ projectStatus(p).label }}<template v-if="p.total"> · {{ p.running }}/{{ p.total }}</template>
                      </span>
                      <span v-if="p.self" class="badge compose">This app</span>
                      <span v-if="!p.dir" class="badge" :title="externalHint(p)">External</span>
                    </div>
                    <div class="c-sub" :title="!p.dir ? externalHint(p) : ''">{{ p.dir ? `${p.dir}/${p.file}` : (p.configFiles || 'Compose file not mounted in yrm_home') }}</div>
                  </div>
                  <div class="item-actions" @click.stop>
                    <button
                      v-if="!p.running"
                      class="prim-btn start"
                      :disabled="p.self"
                      :title="primaryHint(p)"
                      @click="runComposeAction(p, 'up')"
                    ><Icon name="play" :size="12" /><span>Start</span></button>
                    <button
                      v-else
                      class="prim-btn stop"
                      :disabled="p.self"
                      :title="primaryHint(p)"
                      @click="runComposeAction(p, 'stop')"
                    ><Icon name="stop" :size="11" /><span>Stop</span></button>
                    <ActionMenu :items="composeMenu(p)" />
                  </div>
                </div>

                <div v-if="expanded[projectKey(p)]" class="item-detail">
                  <div v-for="c in containersOf(p)" :key="c.id" class="sub-row" @contextmenu="containerContextMenu($event, c)">
                    <span class="dot" :class="containerStatus(c).cls"></span>
                    <div class="c-meta">
                      <div class="sub-name">{{ c.composeService || c.name }} <span class="sub-dim">{{ c.name }}</span></div>
                      <div class="c-sub">{{ c.image }} · {{ containerStatus(c).label }}</div>
                    </div>
                    <div class="ports">
                      <template v-for="pl in portLinks(c)" :key="pl.label">
                        <a v-if="pl.href" class="port" :href="pl.href" target="_blank" rel="noopener" :title="pl.title">{{ pl.label }}<Icon name="link" :size="10" /></a>
                        <span v-else class="port muted">{{ pl.label }}</span>
                      </template>
                    </div>
                    <button class="mini-btn" title="Logs" @click="openLogs(c)"><Icon name="logs" :size="14" /></button>
                    <button class="mini-btn" title="Terminal" :disabled="c.state !== 'running'" @click="openTerminal(c)"><Icon name="terminal" :size="14" /></button>
                  </div>
                  <div v-if="!containersOf(p).length" class="sub-empty">No containers yet. Click Start to create them.</div>
                </div>
              </div>
              <div v-if="!filteredCompose.length" class="empty-ok">No compose stacks found.</div>
            </div>
          </div>

          <!-- CONTAINERS -->
          <div v-else-if="tab === 'containers'" class="ct-page">
            <div class="card-list">
              <div v-for="c in filteredContainers" :key="c.id" class="item-card">
                <div class="item-main static" @contextmenu="containerContextMenu($event, c)">
                  <div class="item-icon"><Icon name="containers" :size="17" /></div>
                  <div class="c-meta">
                    <div class="c-title">
                      <span class="c-name">{{ c.name }}</span>
                      <span class="pill" :class="containerStatus(c).cls"><i></i>{{ containerStatus(c).label }}</span>
                      <button
                        v-if="c.composeProject"
                        class="badge compose clickable"
                        @click="switchTab('compose')"
                      >{{ c.composeProject }}</button>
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
                    <button v-if="c.state !== 'running'" class="prim-btn start" title="Start" @click="runContainerAction(c, 'start')"><Icon name="play" :size="12" /><span>Start</span></button>
                    <button v-else class="prim-btn stop" title="Stop" @click="runContainerAction(c, 'stop')"><Icon name="stop" :size="11" /><span>Stop</span></button>
                    <ActionMenu :items="containerMenu(c)" />
                  </div>
                </div>
              </div>
              <div v-if="!filteredContainers.length" class="empty-ok">No containers found.</div>
            </div>
          </div>

          <!-- IMAGES -->
          <div v-else-if="tab === 'images'" class="ct-page">
            <div class="card-list">
              <div v-for="img in filteredImages" :key="img.id" class="item-card" @contextmenu="imageContextMenu($event, img)">
                <div class="item-main static">
                  <div class="item-icon"><Icon name="images" :size="17" /></div>
                  <div class="c-meta">
                    <div class="c-title">
                      <span class="c-name">{{ img.repoTags[0] }}</span>
                      <span v-if="img.containers > 0" class="pill running"><i></i>In use</span>
                      <span v-else class="pill stopped">Unused</span>
                    </div>
                    <div class="c-sub">{{ img.shortId }} · {{ formatBytes(img.size) }}</div>
                  </div>
                  <div class="item-actions">
                    <ActionMenu :items="imageMenu(img)" />
                  </div>
                </div>
              </div>
              <div v-if="!filteredImages.length" class="empty-ok">No local images.</div>
            </div>
          </div>

          <!-- NETWORK -->
          <div v-else-if="tab === 'network'" class="ct-page">
            <div class="seg net-seg">
              <button :class="{ on: netSub === 'networks' }" @click="netSub = 'networks'">Networks ({{ networks.length }})</button>
              <button :class="{ on: netSub === 'ports' }" @click="netSub = 'ports'">Ports ({{ occupiedPorts.length }})</button>
            </div>

            <div v-if="netSub === 'networks'" class="card-list">
              <div
                v-for="n in filteredNetworks"
                :key="n.id"
                class="item-card"
                :class="{ open: netExpanded[n.id] }"
              >
                <div class="item-main" @click="toggleNet(n)" @contextmenu="openContextMenu($event, networkMenu(n))">
                  <Icon name="chevron" :size="15" class="chev" />
                  <div class="item-icon"><Icon name="network" :size="17" /></div>
                  <div class="c-meta">
                    <div class="c-title">
                      <span class="c-name">{{ n.name }}</span>
                      <span class="pill stopped">{{ n.driver }}</span>
                      <span v-if="n.system" class="badge">Built-in</span>
                      <span v-if="n.internal" class="badge">Internal</span>
                      <span v-if="n.project" class="badge compose">{{ n.project }}</span>
                    </div>
                    <div class="c-sub">
                      <template v-if="n.subnet">{{ n.subnet }}<template v-if="n.gateway"> · gateway {{ n.gateway }}</template></template>
                      <template v-else>No subnet</template>
                    </div>
                  </div>
                  <span class="net-count" :class="{ zero: !n.containers.length }">
                    {{ n.containers.length }} container{{ n.containers.length === 1 ? '' : 's' }}
                  </span>
                  <div class="item-actions" @click.stop>
                    <ActionMenu :items="networkMenu(n)" />
                  </div>
                </div>
                <div v-if="netExpanded[n.id]" class="item-detail">
                  <div v-for="c in n.containers" :key="c.id" class="sub-row">
                    <span class="dot" :class="c.state === 'running' ? 'running' : ''"></span>
                    <div class="c-meta"><div class="sub-name">{{ c.name }}</div></div>
                    <code v-if="c.ip" class="net-ip">{{ c.ip }}</code>
                  </div>
                  <div v-if="!n.containers.length" class="sub-empty">No containers attached.</div>
                </div>
              </div>
              <div v-if="!filteredNetworks.length" class="empty-ok">No networks found.</div>
            </div>

            <div v-else class="card-list">
              <div v-for="(p, idx) in filteredPorts" :key="idx" class="item-card">
                <div class="item-main static port-row">
                  <a v-if="portHref(p)" class="port-big" :href="portHref(p)" target="_blank" rel="noopener">
                    {{ p.hostPort }}<Icon name="link" :size="11" />
                  </a>
                  <span v-else class="port-big muted">{{ p.hostPort }}</span>
                  <span class="port-arrow">→ {{ p.containerPort }}/{{ p.protocol }}</span>
                  <div class="c-meta">
                    <div class="c-title">
                      <span class="dot" :class="p.state === 'running' ? 'running' : ''"></span>
                      <span class="c-name">{{ p.container }}</span>
                      <span v-if="p.project" class="badge compose">{{ p.project }}</span>
                    </div>
                  </div>
                </div>
              </div>
              <div v-if="!filteredPorts.length" class="empty-ok">No published ports.</div>
            </div>
          </div>

          <!-- SETTINGS -->
          <div v-else-if="tab === 'settings'" class="settings-page">
            <div class="panel cfg-card">
              <h3>Docker Source</h3>
              <div class="row">
                <input v-model="dockerHostInput" class="text-in" placeholder="unix:///var/run/docker.sock" />
                <button class="btn primary" @click="saveDockerSettings()">Save</button>
              </div>
            </div>

            <div class="panel cfg-card">
              <h3>Default Compose Directory</h3>
              <p class="cfg-desc">Mounted stack roots: <code>{{ stackRoots.join(', ') }}</code></p>
              <div class="row">
                <input v-model="defaultComposeRoot" class="text-in" readonly />
                <button class="btn" @click="showDefaultRootPicker = true">Browse</button>
              </div>
            </div>
          </div>
  </WindowShell>

    <!-- New Network -->
    <BaseModal :open="showNewNetwork" title="New Network" form @close="showNewNetwork = false" @submit="createNetwork">
      <label class="field">
        <span>Name</span>
        <input v-model="netForm.name" class="text-in" placeholder="my-network" autofocus required />
      </label>
      <div class="nf-row">
        <label class="field">
          <span>Subnet <em>(optional)</em></span>
          <input v-model="netForm.subnet" class="text-in" placeholder="172.30.0.0/16" />
        </label>
        <label class="field">
          <span>Gateway <em>(optional)</em></span>
          <input v-model="netForm.gateway" class="text-in" placeholder="172.30.0.1" :disabled="!netForm.subnet" />
        </label>
      </div>
      <label class="check">
        <input v-model="netForm.internal" type="checkbox" />
        <span>Isolated (no internet access)</span>
      </label>
      <template #footer>
        <button type="button" class="btn" @click="showNewNetwork = false">Cancel</button>
        <button type="submit" class="btn primary" :disabled="creatingNetwork || !netForm.name.trim()">
          {{ creatingNetwork ? 'Creating…' : 'Create' }}
        </button>
      </template>
    </BaseModal>

    <!-- Clean Up Disk -->
    <BaseModal :open="showCleanup" title="Clean Up Disk" :width="460" form @close="showCleanup = false" @submit="runCleanup">
      <p class="form-hint">Running containers and the images, volumes and cache they use are never touched.</p>
      <div class="cu-list">
        <label v-for="k in DISK_KINDS" :key="k.key" class="cu-row" :class="{ risky: k.risky }">
          <input v-model="cleanupSel[k.prune]" type="checkbox" />
          <div class="cu-meta">
            <div class="cu-name">{{ k.pruneLabel }}</div>
            <div class="cu-hint">{{ k.hint }}</div>
          </div>
          <span class="cu-size">{{ disk ? formatBytes(disk[k.key].reclaimable) : '…' }}</span>
        </label>
      </div>
      <template #footer>
        <span class="cu-total">Frees up to <b>{{ formatBytes(cleanupTotal) }}</b></span>
        <button type="button" class="btn" @click="showCleanup = false">Cancel</button>
        <button type="submit" class="btn primary" :disabled="cleaning || !Object.values(cleanupSel).some(Boolean)">
          {{ cleaning ? 'Cleaning…' : 'Clean Up' }}
        </button>
      </template>
    </BaseModal>

    <!-- Pull Image -->
    <BaseModal :open="showPullModal" title="Pull Image" form @close="showPullModal = false" @submit="pullImage">
      <label class="field">
        <span>Image</span>
        <input v-model="pullImageRef" class="text-in" placeholder="nginx:latest or ghcr.io/user/app:latest" autofocus required />
      </label>
      <template #footer>
        <button type="button" class="btn" @click="showPullModal = false">Cancel</button>
        <button type="submit" class="btn primary" :disabled="pulling">{{ pulling ? 'Pulling…' : 'Pull' }}</button>
      </template>
    </BaseModal>

    <LogDrawer :open="showLogs" :container="activeLogContainer" @close="showLogs = false" />
    <TerminalDrawer :open="showTerm" :container="activeTermContainer" @close="showTerm = false" />
    <ComposeEditorModal
      :open="showComposeEditor"
      :isNew="composeEditorIsNew"
      :defaultRoot="defaultComposeRoot"
      :initialDir="editingComposeDir"
      @close="showComposeEditor = false"
      @saved="handleComposeSaved"
    />
    <FolderPickerModal
      :open="showDefaultRootPicker"
      :initialPath="defaultComposeRoot"
      @close="showDefaultRootPicker = false"
      @select="onDefaultRootPicked"
    />
  <!-- Outside the window so "View details" from a toast works even when Docker is closed. -->
  <TaskProgressModal :task="task" @close="hideTask" />
</template>

<style scoped>
.head-search { width: 210px; padding: 6px 10px; font-size: 12px; }
.offline-box { margin: auto; text-align: center; display: flex; flex-direction: column; align-items: center; gap: 10px; color: var(--c-text-2); }
.offline-box p { font-size: 12px; color: var(--c-text-3); }

.ov-page, .ct-page { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
.settings-page { display: flex; flex-direction: column; gap: 14px; max-width: 640px; }
.cfg-card { display: flex; flex-direction: column; gap: 8px; }
.cfg-card h3 { font-size: 14px; }
.cfg-desc { font-size: 12px; color: var(--c-text-3); }
.cfg-desc code { background: rgba(255, 255, 255, 0.1); padding: 1px 6px; border-radius: 5px; }

/* Overview */
.ov-page { overflow-y: auto; }
.ov-card {
  background: var(--c-surface);
  border: 1px solid var(--c-border);
  border-radius: var(--r-lg);
  padding: 16px 18px;
}
.ov-h { font-size: var(--fs-md); font-weight: 600; color: var(--c-text); }

.ov-banner {
  --hl: var(--c-success);
  --hl-soft: rgba(34, 197, 94, 0.14);
  flex-shrink: 0;
  border-radius: var(--r-lg);
  border: 1px solid color-mix(in srgb, var(--hl) 35%, transparent);
  background: linear-gradient(90deg, var(--hl-soft), transparent 70%);
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ov-banner.warn { --hl: var(--c-warn); --hl-soft: rgba(245, 158, 11, 0.14); }
.ov-banner.bad { --hl: var(--c-danger); --hl-soft: rgba(239, 68, 68, 0.14); }
.bn-main { display: flex; align-items: center; gap: 12px; }
.bn-badge {
  width: 38px;
  height: 38px;
  flex: none;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--hl-soft);
  color: var(--hl);
}
.bn-title { font-size: var(--fs-lg); font-weight: 600; color: var(--hl); }
.bn-detail { font-size: var(--fs-sm); color: var(--c-text-2); }
.bn-issues { display: flex; flex-direction: column; gap: 2px; max-height: 120px; overflow-y: auto; padding-left: 50px; }
.bn-issue { display: flex; align-items: center; gap: 10px; padding: 4px 8px; border-radius: var(--r-sm); font-size: var(--fs-sm); }
.bn-issue:hover { background: var(--c-hover); }
.bn-name { font-weight: 500; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bn-why { flex: 1; color: var(--c-text-3); font-size: 12px; white-space: nowrap; }

.ov-kpis { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; flex-shrink: 0; }
.kpi {
  display: grid;
  grid-template-columns: auto 1fr;
  grid-template-rows: auto auto;
  column-gap: 12px;
  align-items: center;
  padding: 14px 16px;
  border-radius: var(--r-lg);
  border: 1px solid var(--c-border);
  background: var(--c-surface);
  color: var(--c-text);
  text-align: left;
  cursor: pointer;
  transition: background 0.12s ease;
}
.kpi:hover { background: var(--c-surface-2); }
.kpi-icon {
  grid-row: 1 / 3;
  width: 36px;
  height: 36px;
  border-radius: var(--r-md);
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--c-accent-soft);
  color: var(--c-accent-text);
}
.kpi-num { font-size: 20px; font-weight: 600; line-height: 1.2; font-variant-numeric: tabular-nums; white-space: nowrap; }
.kpi-num small { font-size: 13px; font-weight: 400; color: var(--c-text-3); }
.kpi-lbl { font-size: var(--fs-xs); color: var(--c-text-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.ov-grid { flex: 1; min-height: 340px; display: grid; grid-template-columns: minmax(0, 1.7fr) minmax(280px, 1fr); gap: 12px; }
.ov-side { display: flex; flex-direction: column; gap: 12px; min-height: 0; }

.usage { display: flex; flex-direction: column; gap: 14px; min-height: 0; }
.us-head { display: flex; align-items: center; justify-content: space-between; }
.us-live { font-weight: 400; font-size: 11px; color: var(--c-text-3); margin-left: 6px; }
.us-totals { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.us-total { padding: 10px 12px; border-radius: var(--r-md); background: var(--c-surface); border: 1px solid var(--c-border); display: flex; flex-direction: column; gap: 7px; }
.us-total-top { display: flex; justify-content: space-between; align-items: baseline; font-size: var(--fs-sm); color: var(--c-text-2); }
.us-total-top b { font-size: var(--fs-lg); color: var(--c-text); font-variant-numeric: tabular-nums; }
.us-total-top b small { font-size: 11.5px; font-weight: 400; color: var(--c-text-3); }
.us-chart { height: 64px; margin: 0 -2px; }
.us-total-sub { font-size: 11px; color: var(--c-text-3); }
.us-list { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.us-scroll { flex: 1; min-height: 0; overflow-y: auto; }
.us-row {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) minmax(0, 1fr);
  gap: 16px;
  align-items: center;
  padding: 8px 4px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.05);
  font-size: var(--fs-sm);
}
.us-scroll .us-row:last-child { border-bottom: none; }
.us-cols { font-size: 11px; color: var(--c-text-3); padding-top: 0; }
.us-name { display: flex; align-items: center; gap: 8px; min-width: 0; }
.us-proj { font-size: 11px; color: var(--c-text-3); white-space: nowrap; }
.us-metric { display: flex; align-items: center; gap: 10px; }
.us-metric span { width: 64px; flex: none; text-align: right; font-variant-numeric: tabular-nums; color: var(--c-text-2); }
.us-empty { padding: 24px 0; }
.bar { flex: 1; height: 6px; border-radius: 99px; background: rgba(255, 255, 255, 0.08); overflow: hidden; }
.bar i { display: block; height: 100%; border-radius: 99px; transition: width 0.4s ease; }
.bar i.cpu { background: #60a5fa; }
.bar i.mem { background: #a78bfa; }

.storage { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 12px; }
.st-head { display: flex; align-items: center; justify-content: space-between; }
.st-empty { font-size: var(--fs-sm); color: var(--c-text-3); padding: 12px 0; }
.st-body { flex: 1; display: flex; align-items: center; gap: 20px; min-height: 0; }
.st-donut { position: relative; width: 116px; height: 116px; flex: none; }
.st-donut svg { width: 100%; height: 100%; transform: rotate(0deg); }
.st-donut circle { transition: stroke-dasharray 0.4s ease; }
.st-donut-label { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; }
.st-donut-label b { font-size: var(--fs-md); font-weight: 600; font-variant-numeric: tabular-nums; }
.st-donut-label span { font-size: 11px; color: var(--c-text-3); }
.st-rows { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 10px; }
.st-row { display: flex; align-items: center; gap: 8px; font-size: var(--fs-sm); }
.st-swatch { width: 9px; height: 9px; border-radius: 3px; flex: none; }
.st-name { flex: 1; min-width: 0; white-space: nowrap; }
.st-name em { font-style: normal; color: var(--c-text-3); margin-left: 4px; font-size: 11px; }
.st-row b { font-weight: 500; font-variant-numeric: tabular-nums; white-space: nowrap; }
.st-free { font-size: 12px; color: var(--c-text-3); border-top: 1px solid var(--c-border); padding-top: 10px; }
.st-free b { color: var(--c-text); font-weight: 600; }

.engine { display: flex; flex-direction: column; gap: 12px; }
.eng-list { display: flex; flex-direction: column; gap: 8px; font-size: var(--fs-sm); }
.eng-list > div { display: flex; justify-content: space-between; gap: 12px; padding-bottom: 7px; border-bottom: 1px solid rgba(255, 255, 255, 0.05); }
.eng-list > div:last-child { border-bottom: none; padding-bottom: 0; }
.eng-list dt { color: var(--c-text-3); white-space: nowrap; }
.eng-list dd { text-align: right; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.eng-list code { font-size: 11.5px; background: rgba(255, 255, 255, 0.08); padding: 1px 6px; border-radius: 5px; }

.dot.bad { background: var(--c-danger); }
.dot.stopped { background: #94a3b8; }

.seg { display: inline-flex; gap: 2px; padding: 3px; border-radius: var(--r-md); background: rgba(255, 255, 255, 0.06); align-self: flex-start; flex-shrink: 0; }
.seg button {
  padding: 5px 12px;
  border-radius: var(--r-sm);
  border: none;
  background: transparent;
  color: var(--c-text-2);
  font-size: 12px;
  cursor: pointer;
}
.seg button.on { background: rgba(255, 255, 255, 0.14); color: #fff; }

/* Clean up dialog */
.cu-list { display: flex; flex-direction: column; border: 1px solid var(--c-border); border-radius: var(--r-md); overflow: hidden; }
.cu-row { display: flex; align-items: center; gap: 12px; padding: 11px 14px; cursor: pointer; }
.cu-row + .cu-row { border-top: 1px solid var(--c-border); }
.cu-row:hover { background: var(--c-hover); }
.cu-row input { accent-color: var(--c-accent); }
.cu-meta { flex: 1; min-width: 0; }
.cu-name { font-size: var(--fs-md); }
.cu-hint { font-size: 11.5px; color: var(--c-text-3); }
.cu-row.risky .cu-hint { color: var(--c-warn-text); }
.cu-size { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.cu-total { margin-right: auto; align-self: center; font-size: var(--fs-sm); color: var(--c-text-3); }
.cu-total b { color: var(--c-text); }

@media (max-width: 980px) {
  .ov-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .ov-grid { grid-template-columns: 1fr; }
}

/* Network */
.net-count { font-size: 11.5px; color: var(--c-text-2); white-space: nowrap; }
.net-count.zero { color: var(--c-text-3); }
.net-ip { font-size: 11.5px; color: var(--c-text-2); background: rgba(255, 255, 255, 0.06); padding: 1px 7px; border-radius: 6px; }
.port-row { gap: 14px; }
.port-big {
  min-width: 74px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 15px;
  font-weight: 600;
  color: var(--c-accent-text);
  text-decoration: none;
  font-variant-numeric: tabular-nums;
}
a.port-big:hover { color: #bfdbfe; }
.port-big.muted { color: var(--c-text-2); }
.port-arrow { font-size: 12px; color: var(--c-text-3); min-width: 90px; }
.nf-row { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.panel {
  background: var(--c-surface);
  border: 1px solid var(--c-border);
  border-radius: var(--r-lg);
  padding: 14px;
}
.row { display: flex; align-items: center; gap: 8px; }
.c-meta { flex: 1; min-width: 0; }
.c-title { display: flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 500; }
.c-title code { font-size: 12px; }
.badge {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.09);
  color: var(--c-text-2);
  font-weight: 400;
  border: none;
}
.badge.compose {
  background: rgba(59, 130, 246, 0.2);
  border: 1px solid rgba(96, 165, 250, 0.35);
  color: var(--c-accent-text);
}
.badge.clickable { cursor: pointer; }
.c-sub { font-size: 11px; color: var(--c-text-3); margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.empty-ok { margin: auto; font-size: 13px; color: var(--c-text-3); }

/* Card lists (Compose / Containers) */
.card-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 8px; padding-right: 2px; }
.card-list > .empty-ok { padding: 40px 0; }
.item-card {
  flex-shrink: 0;
  border-radius: var(--r-lg);
  background: var(--c-surface);
  border: 1px solid var(--c-border);
  transition: background 0.12s ease, border-color 0.12s ease;
}
.item-card:hover { background: rgba(255, 255, 255, 0.06); }
.item-card.open { border-color: rgba(96, 165, 250, 0.3); }
.item-main { display: flex; align-items: center; gap: 12px; padding: 11px 14px; cursor: pointer; }
.item-main.static { cursor: default; }
.chev { color: var(--c-text-3); transform: rotate(-90deg); transition: transform 0.15s ease; }
.item-card.open .chev { transform: rotate(0deg); }
.item-icon {
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(59, 130, 246, 0.14);
  color: var(--c-accent-text);
}
.c-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.item-actions { display: flex; align-items: center; gap: 6px; flex: none; }
.pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  font-weight: 500;
  padding: 2px 8px;
  border-radius: 999px;
  white-space: nowrap;
  background: rgba(148, 163, 184, 0.16);
  color: #cbd5e1;
}
.pill i { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.pill.running { background: rgba(34, 197, 94, 0.16); color: var(--c-success-text); }
.pill.partial { background: rgba(245, 158, 11, 0.16); color: var(--c-warn-text); }
.pill.stopped { background: rgba(148, 163, 184, 0.14); color: #94a3b8; }
.prim-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 74px;
  height: 28px;
  padding: 0 11px;
  border-radius: 9px;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.08);
  color: #fff;
}
.prim-btn.start { background: rgba(34, 197, 94, 0.2); border-color: rgba(74, 222, 128, 0.45); color: #bbf7d0; }
.prim-btn.start:hover:not(:disabled) { background: rgba(34, 197, 94, 0.3); }
.prim-btn.stop { background: rgba(239, 68, 68, 0.14); border-color: rgba(248, 113, 113, 0.4); color: #fecaca; }
.prim-btn.stop:hover:not(:disabled) { background: rgba(239, 68, 68, 0.24); }
.prim-btn:disabled { opacity: 0.38; cursor: not-allowed; }
.ports { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 4px; max-width: 260px; }
.port {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 6px;
  background: rgba(59, 130, 246, 0.14);
  color: var(--c-accent-text);
  text-decoration: none;
  white-space: nowrap;
}
a.port:hover { background: rgba(59, 130, 246, 0.26); color: #bfdbfe; }
.port.muted { background: rgba(255, 255, 255, 0.06); color: var(--c-text-3); }
.item-detail {
  border-top: 1px solid rgba(255, 255, 255, 0.07);
  padding: 8px 14px 10px 54px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sub-row { display: flex; align-items: center; gap: 10px; padding: 6px 8px; border-radius: 9px; }
.sub-row:hover { background: rgba(255, 255, 255, 0.04); }
.dot { width: 8px; height: 8px; border-radius: 50%; flex: none; background: #64748b; }
.dot.running { background: var(--c-success); }
.dot.partial { background: var(--c-warn); }
.sub-name { font-size: 12.5px; font-weight: 500; }
.sub-dim { font-weight: 400; font-size: 11px; color: var(--c-text-3); margin-left: 4px; }
.sub-empty { font-size: 12px; color: var(--c-text-3); padding: 6px 8px; }
.mini-btn {
  width: 26px;
  height: 26px;
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: var(--c-text-2);
  cursor: pointer;
}
.mini-btn:hover:not(:disabled) { background: rgba(255, 255, 255, 0.1); color: #fff; }
.mini-btn:disabled { opacity: 0.3; cursor: not-allowed; }

</style>
