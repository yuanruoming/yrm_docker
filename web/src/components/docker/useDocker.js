// Shared state and actions for the Docker window. One instance for the whole app
// (module scope), so pages, detail views and dialogs all see the same data.
import { computed, reactive, ref, shallowRef } from 'vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { toast } from '../../lib/toast'
import { openContextMenu } from '../../lib/menu'
import { addContainersToHome, webPort } from '../../lib/homeApps'
import { rememberUpdateResult, versionChange } from '../../lib/about'

// ---------------------------------------------------------------- data
export const loading = ref(false)
export const overview = ref({ available: false })
export const containers = ref([])
export const composeProjects = ref([])
export const images = ref([])
export const networks = ref([])
export const occupiedPorts = ref([])
export const defaultComposeRoot = ref('/docker')
export const dockerHostInput = ref('unix:///var/run/docker.sock')
export const stackRoots = ref([])

// silent: background refresh (Docker events), no loading state and no error toast.
let loadRunning = null
let loadAgain = false

export async function loadData(silent = false) {
  if (loadRunning) {
    // One refresh at a time; a request during it queues exactly one more.
    loadAgain = true
    return loadRunning
  }
  loadRunning = doLoad(silent)
  try {
    await loadRunning
  } finally {
    loadRunning = null
  }
  if (loadAgain) {
    loadAgain = false
    await loadData(true)
  }
}

async function doLoad(silent) {
  if (!silent) loading.value = true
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

    resumeTasks()
    if (overview.value.available) {
      const [ct, imgs, nets] = await Promise.all([
        apiFetch('/api/docker/containers'),
        apiFetch('/api/docker/images'),
        apiFetch('/api/docker/networks'),
      ])
      containers.value = ct.containers || []
      images.value = imgs.images || []
      imageCheck.lastChecked = imgs.lastChecked || 0
      networks.value = nets.networks || []
      occupiedPorts.value = nets.ports || []
    } else {
      containers.value = []
      images.value = []
      networks.value = []
      occupiedPorts.value = []
    }
  } catch (e) {
    if (!silent) toast.error(e.message || 'Failed to load Docker state')
  } finally {
    if (!silent) loading.value = false
  }
}

// Docker events while the window is open: refresh quietly when something changes.
let events = null

export function startEvents() {
  if (events) return
  events = new EventSource('/api/docker/events')
  events.addEventListener('change', () => loadData(true))
}

export function stopEvents() {
  if (events) events.close()
  events = null
}

// ---------------------------------------------------------------- formatting
export function formatBytes(bytes) {
  if (!bytes) return '0 MB'
  const gb = bytes / (1024 * 1024 * 1024)
  if (gb >= 1) return gb.toFixed(2) + ' GB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

export function formatMem(bytes) {
  if (!bytes) return '0 MB'
  const mb = bytes / (1024 * 1024)
  return mb >= 1024 ? (mb / 1024).toFixed(2) + ' GB' : mb.toFixed(mb < 10 ? 1 : 0) + ' MB'
}

export function projectKey(p) {
  return p.name + '|' + (p.dir || '')
}

// Services whose image has a newer version (last manual check, or already pulled).
export function updatesOf(p) {
  return containersOf(p).filter((c) => c.updateAvailable).map((c) => c.composeService || c.name)
}

export function containersOf(p) {
  const name = p.name.toLowerCase()
  return containers.value
    .filter((c) => (c.composeProject || '').toLowerCase() === name)
    .sort((a, b) => (a.composeService || a.name).localeCompare(b.composeService || b.name))
}

export function projectStatus(p) {
  if (!p.total) return { cls: 'stopped', label: 'Not created' }
  if (p.status === 'running') return { cls: 'running', label: 'Running' }
  if (p.status === 'partial') return { cls: 'partial', label: 'Partial' }
  return { cls: 'stopped', label: 'Stopped' }
}

export function containerStatus(c) {
  const map = { running: 'Running', exited: 'Stopped', created: 'Created', paused: 'Paused', restarting: 'Restarting', dead: 'Dead', removing: 'Removing' }
  const cls = c.state === 'running' ? 'running' : (c.state === 'restarting' || c.state === 'paused') ? 'partial' : 'stopped'
  return { cls, label: map[c.state] || c.state }
}

// "8080→80/tcp" → { label: '8080→80', href: 'http://<host>:8080' }; unpublished ports have no link.
export function portLinks(c) {
  return (c.ports || []).map((p) => {
    const m = /^(\d+)→(\d+)\/(\w+)$/.exec(p)
    if (!m) return { label: p, href: '' }
    const href = m[3] === 'tcp' ? `${window.location.protocol}//${window.location.hostname}:${m[1]}` : ''
    return { label: `${m[1]}→${m[2]}`, href, title: p }
  })
}

// ---------------------------------------------------------------- navigation
// null = the list pages; otherwise a detail view inside the window.
// { kind: 'project', key, tab, service } | { kind: 'container', id, tab }
export const view = ref(null)

// A detail view with unsaved edits registers a guard: () => Promise<boolean> (true = may leave).
let leaveGuard = null
export function setLeaveGuard(fn) {
  leaveGuard = fn
}

export function clearLeaveGuard(fn) {
  if (leaveGuard === fn) leaveGuard = null
}

async function mayLeave() {
  return leaveGuard ? leaveGuard() : true
}

export async function openProject(p, tab = 'info', service = '') {
  if (view.value && !(await mayLeave())) return
  view.value = { kind: 'project', key: projectKey(p), tab, service }
}

export async function openContainer(c, tab = 'info') {
  if (view.value && !(await mayLeave())) return
  view.value = { kind: 'container', id: c.id, tab }
}

// Returns false when the user chose to stay (unsaved edits).
export async function closeDetail() {
  if (view.value && !(await mayLeave())) return false
  view.value = null
  return true
}

// ---------------------------------------------------------------- project state helpers
// all = every container is running; Start stays available while only some are.
export function allRunning(p) {
  return (p.total || 0) > 0 && p.running === p.total
}

// Services whose container was created from an older version of the YAML.
// { [projectKey]: ['web', ...] } — filled by checkPending (detail view).
export const pending = ref({})

export async function checkPending(p) {
  if (!p.dir) return
  try {
    const { hashes } = await apiFetch(`/api/docker/compose/hashes?dir=${encodeURIComponent(p.dir)}`)
    const changed = []
    for (const c of containersOf(p)) {
      const svc = c.composeService
      if (svc && c.composeConfigHash && hashes?.[svc] && hashes[svc] !== c.composeConfigHash && !changed.includes(svc)) {
        changed.push(svc)
      }
    }
    pending.value = { ...pending.value, [projectKey(p)]: changed }
  } catch {
    // invalid YAML etc.: no badge; Build will show the real error
    pending.value = { ...pending.value, [projectKey(p)]: [] }
  }
}

export function pendingOf(p) {
  return pending.value[projectKey(p)] || []
}

// ---------------------------------------------------------------- container actions
export async function runContainerAction(c, action) {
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
    if (action === 'remove' && view.value?.kind === 'container' && view.value.id === c.id) closeDetail()
    await loadData()
  } catch (e) {
    toast.error(`Could not ${action === 'remove' ? 'delete' : action} ${c.name}: ${e.message}`)
  }
}

// ---------------------------------------------------------------- compose editor
export const editor = reactive({ open: false, isNew: true, dir: '' })

export function openNewCompose() {
  Object.assign(editor, { open: true, isNew: true, dir: '' })
}

export function openEditCompose(p) {
  Object.assign(editor, { open: true, isNew: false, dir: p.dir })
}

export async function handleComposeSaved({ dir, filename, content, mode, env, addToHome }) {
  editor.open = false
  if (mode === 'save') {
    try {
      await apiFetch('/api/docker/compose/save', {
        method: 'POST',
        body: JSON.stringify({ dir, filename, content, mode: 'save', env }),
      })
      toast.success('Compose file saved')
      await loadData()
    } catch (e) {
      toast.error(e.message || 'Save failed')
    }
    return
  }
  const ok = await streamTask(mode, dir, '/api/docker/compose/save', { dir, filename, content, mode, env })
  if (ok && addToHome) {
    const p = composeProjects.value.find((x) => x.dir === dir)
    if (p) await addContainersToHome(containersOf(p), { silentWhenNone: true })
  }
}

// ---------------------------------------------------------------- task runner (progress modal)
const COMPOSE_TASKS = {
  up: {
    title: 'Start project',
    steps: [{ label: 'Preparing images', match: /Pull|Build/i }, { label: 'Starting containers', match: /Creat|Start|Running|Recreat/i }],
    done: 'Project is up and running.',
  },
  build: {
    title: 'Build project',
    steps: [{ label: 'Building images', match: /Build|#\d/i }, { label: 'Starting containers', match: /Creat|Start|Running|Recreat/i }],
    done: 'Images built and containers started.',
  },
  stop: { title: 'Stop project', steps: [{ label: 'Stopping containers' }], done: 'All containers stopped.' },
  restart: { title: 'Restart project', steps: [{ label: 'Restarting containers' }], done: 'All containers restarted.' },
  'svc-up': { title: 'Start service', steps: [{ label: 'Starting service' }], done: 'Service is running.' },
  'svc-stop': { title: 'Stop service', steps: [{ label: 'Stopping service' }], done: 'Service stopped.' },
  'svc-restart': { title: 'Restart service', steps: [{ label: 'Restarting service' }], done: 'Service restarted.' },
  pull: { title: 'Pull images', steps: [{ label: 'Pulling images' }], done: null },
  update: {
    title: 'Update project',
    steps: [{ label: 'Pulling new images' }, { label: 'Recreating containers', match: /\$ docker compose up/ }],
    done: null,
  },
  'ext-start': { title: 'Start project', steps: [{ label: 'Starting containers' }], done: 'All containers started.' },
  'ext-stop': { title: 'Stop project', steps: [{ label: 'Stopping containers' }], done: 'All containers stopped.' },
  'ext-restart': { title: 'Restart project', steps: [{ label: 'Restarting containers' }], done: 'All containers restarted.' },
  delete: {
    title: 'Delete project',
    steps: [{ label: 'Removing containers & networks' }, { label: 'Deleting project folder', match: /\$ rm -rf/ }],
    done: 'Project deleted.',
  },
  down: {
    title: 'Shut down project',
    steps: [{ label: 'Stopping containers', match: /Stop/i }, { label: 'Removing containers & networks', match: /Remov/i }],
    done: 'Project stopped and removed.',
  },
}

// Each run gets its own reactive task object, so several can run in the background.
const IDLE_TASK = { open: false, title: '', subtitle: '', steps: [], running: false, ok: null, summary: '', output: '' }
export const task = shallowRef(IDLE_TASK)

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
export function hideTask() {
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
  // The outcome is always a toast; "View details" only when the window is hidden.
  const visible = t.open && task.value === t
  const first = (t.summary || '').split('\n')[0]
  if (t.ok) toast.success(`${taskLabel(t)}: ${first}`)
  else toast.error(`${taskLabel(t)} failed. ${first}`, visible ? {} : { action: { label: 'View details', fn: () => showTask(t) } })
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

async function getCsrfHeader() {
  const me = await apiFetch('/api/auth/me')
  return me.csrfToken || ''
}

// Compose tasks run on the server; a request only follows the output. Task IDs this
// page is already following, so resumeTasks() does not attach twice.
const followed = new Set()

// quiet: no progress window, only a progress toast (window on failure via "View details").
function streamTask(kind, subtitle, url, body, quiet = false) {
  return followStream(kind, subtitle, quiet, async () => {
    const csrf = await getCsrfHeader()
    return fetch(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-CSRF-Token': csrf,
        // Echoed back by GET /api/docker/tasks so a reloaded page can show the task again.
        'X-Task-Label': encodeURIComponent(JSON.stringify({ kind, subtitle })),
      },
      body: JSON.stringify(body),
    })
  })
}

// After a reload: follow the compose tasks that are still running on the server.
let resumed = false
async function resumeTasks() {
  if (resumed) return
  resumed = true
  let list = []
  try {
    list = (await apiFetch('/api/docker/tasks')).tasks || []
  } catch {
    return
  }
  for (const it of list) {
    if (!it.running || followed.has(it.id)) continue
    followed.add(it.id)
    let label = {}
    try { label = JSON.parse(decodeURIComponent(it.label || '')) } catch { /* no label */ }
    followStream(label.kind || 'task', label.subtitle || it.dir, true, () => fetch(`/api/docker/tasks/${it.id}/stream`))
  }
}

async function followStream(kind, subtitle, quiet, open) {
  const def = COMPOSE_TASKS[kind] || { title: kind, steps: [{ label: 'Running' }], done: 'Done.' }
  const matchers = def.steps.map((st) => st.match || null)
  const fields = {
    title: def.title,
    subtitle,
    steps: def.steps.map((st, i) => ({ label: st.label, state: i === 0 ? 'active' : 'pending' })),
  }
  let t
  if (quiet) {
    t = reactive({ open: false, running: true, ok: null, summary: '', output: '', progressToast: 0, ...fields })
    t.progressToast = toast.progress(`${taskLabel(t)}…`, { onClick: () => showTask(t) })
  } else {
    t = newTask(fields)
  }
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
    const res = await open()
    const id = res.headers.get('X-Task-Id')
    if (id) followed.add(id)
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
  return ok
}

// ---------------------------------------------------------------- compose actions
// Start / Stop / Restart are quick: progress toast only. Build / Update / Down show the window.
const QUIET = new Set(['up', 'stop', 'restart'])

export async function runComposeAction(p, action) {
  if (!p.dir) {
    // External project: compose file not mounted, act on containers via the Engine API.
    const map = { up: 'start', stop: 'stop', restart: 'restart' }
    if (!map[action]) return
    await streamTask(`ext-${map[action]}`, p.name, '/api/docker/compose/external-action', { project: p.name, action: map[action] }, true)
    return
  }
  if (action === 'update' && p.self) {
    await selfUpdate(p)
    return
  }
  if (action === 'down' && !(await confirmDialog({
    title: 'Shut down project?',
    message: `"${p.name}" will be stopped and its containers and networks removed. The compose file and data in the project folder are kept, so Start brings it back.`,
    confirmText: 'Down',
    danger: true,
  }))) return
  await streamTask(action, p.name, '/api/docker/compose/action', { dir: p.dir, filename: p.file, action, project: p.name }, QUIET.has(action))
  if (action === 'build' || action === 'up' || action === 'update') checkPending(p)
}

// Delete: down (+ named volumes if chosen) and remove the project folder.
export const deleteDialog = reactive({ open: false, project: null, volumes: false })

export function openDeleteProject(p) {
  Object.assign(deleteDialog, { open: true, project: p, volumes: false })
}

export async function deleteProject() {
  const p = deleteDialog.project
  if (!p) return
  deleteDialog.open = false
  if (view.value?.kind === 'project' && view.value.key === projectKey(p)) view.value = null
  await streamTask('delete', p.name, '/api/docker/compose/delete', { dir: p.dir, project: p.name, volumes: deleteDialog.volumes })
}

// One service of a project. Uses compose (so a container stuck in "Created" is recreated);
// external projects fall back to the container itself.
export async function runServiceAction(p, c, action) {
  if (!p.dir || !c.composeService) {
    await runContainerAction(c, action === 'up' ? 'start' : action)
    return
  }
  await streamTask(`svc-${action}`, `${p.name} › ${c.composeService}`, '/api/docker/compose/action',
    { dir: p.dir, filename: p.file, action, project: p.name, services: [c.composeService] }, true)
  if (action === 'up') checkPending(p)
}

// Self-update: a helper container pulls + recreates yrm_docker, we poll until it is back.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function selfUpdate(p) {
  if (!(await confirmDialog({
    title: 'Update yrm_docker?',
    message: 'yrm_docker will download the latest image and restart itself. This page reconnects automatically.',
    confirmText: 'Update',
  }))) return

  const t = newTask({
    title: 'Update yrm_docker',
    subtitle: p.name,
    steps: [
      { label: 'Pulling new image', state: 'active' },
      { label: 'Restarting yrm_docker', state: 'pending' },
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
  let startVersion = ''
  try {
    const res = await apiFetch('/api/docker/compose/self-update', {
      method: 'POST',
      body: JSON.stringify({ dir: p.dir, filename: p.file }),
    })
    startBoot = res.bootId
    startVersion = res.version || ''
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
      const change = versionChange(startVersion, st.version || '')
      rememberUpdateResult(change ? `yrm_docker updated: ${change}` : `yrm_docker restarted · ${st.version || ''}`)
      succeed('yrm_docker was updated and restarted. Reloading the page…')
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
  fail('Timed out waiting for yrm_docker to come back. Check `docker logs` on the host.')
}

// ---------------------------------------------------------------- menus
export const SELF_HINT = 'This is yrm_docker itself. Use Update instead.'

export function externalHint(p) {
  return p.configFiles
    ? `Compose file is on the host at ${p.configFiles}. Mount that folder into yrm_docker to manage it here.`
    : 'Compose file is outside the mounted stack roots. Mount its folder into yrm_docker to manage it here.'
}

// inDetail: the detail view already has Logs / Terminal tabs, so leave those out.
export function composeMenu(p, inDetail = false) {
  const ext = !p.dir
  const running = (p.running || 0) > 0
  const extHint = externalHint(p)
  const changed = pendingOf(p)
  return [
    {
      label: 'Build',
      icon: 'build',
      dot: changed.length > 0,
      note: changed.length ? `YAML changed (${changed.join(', ')}). Build to apply.` : 'Rebuild and recreate all containers.',
      disabled: ext || p.self,
      hint: ext ? extHint : SELF_HINT,
      action: () => runComposeAction(p, 'build'),
    },
    { label: 'Restart', icon: 'restart', disabled: p.self || !running, hint: p.self ? SELF_HINT : 'Project is not running.', action: () => runComposeAction(p, 'restart') },
    { label: 'Update', icon: 'update', disabled: ext || !running, hint: ext ? extHint : 'Start the project first.', note: 'Pull newer images and recreate changed services.', action: () => runComposeAction(p, 'update') },
    ...(inDetail ? [] : [
      { sep: true },
      { label: 'Logs', icon: 'logs', disabled: !p.total, hint: 'Project has no containers.', action: () => openProject(p, 'logs') },
      { label: 'Terminal', icon: 'terminal', disabled: !running, hint: 'Project is not running.', action: () => openProject(p, 'terminal') },
    ]),
    { sep: true },
    {
      label: 'Add to Home',
      icon: 'plus',
      disabled: !containersOf(p).some((c) => webPort(c)),
      hint: 'No service publishes a web port.',
      action: () => addContainersToHome(containersOf(p)),
    },
    { sep: true },
    { label: 'Down', icon: 'power', danger: true, disabled: ext || p.self || !p.total, hint: ext ? extHint : p.self ? SELF_HINT : 'Project has no containers.', note: 'Remove containers and networks. Files and data stay.', action: () => runComposeAction(p, 'down') },
    { label: 'Delete…', icon: 'trash', danger: true, disabled: ext || p.self, hint: ext ? extHint : SELF_HINT, action: () => openDeleteProject(p) },
  ]
}

// Shared "Add to Home" item for containers / services.
export function addToHomeItem(c) {
  return {
    label: 'Add to Home',
    icon: 'plus',
    disabled: !webPort(c),
    hint: 'No web port is published.',
    action: () => addContainersToHome([c]),
  }
}

export function containerMenu(c) {
  const running = c.state === 'running'
  return [
    { label: 'Restart', icon: 'restart', disabled: !running, hint: 'Container is not running.', action: () => runContainerAction(c, 'restart') },
    { label: 'Logs', icon: 'logs', action: () => openContainer(c, 'logs') },
    { label: 'Terminal', icon: 'terminal', disabled: !running, hint: 'Container is not running.', action: () => openContainer(c, 'terminal') },
    { sep: true },
    addToHomeItem(c),
    { sep: true },
    { label: 'Delete', icon: 'trash', danger: true, action: () => runContainerAction(c, 'remove') },
  ]
}

// Right-click menus: same items as •••, plus the primary Start/Stop action on top.
export function composeContextMenu(ev, p) {
  openContextMenu(ev, [
    allRunning(p)
      ? { label: 'Stop', icon: 'stop', disabled: p.self, hint: SELF_HINT, action: () => runComposeAction(p, 'stop') }
      : { label: 'Start', icon: 'play', disabled: p.self, hint: SELF_HINT, action: () => runComposeAction(p, 'up') },
    { sep: true },
    ...composeMenu(p),
  ])
}

export function containerContextMenu(ev, c) {
  const running = c.state === 'running'
  openContextMenu(ev, [
    running
      ? { label: 'Stop', icon: 'stop', action: () => runContainerAction(c, 'stop') }
      : { label: 'Start', icon: 'play', action: () => runContainerAction(c, 'start') },
    { sep: true },
    ...containerMenu(c),
  ])
}

// ---------------------------------------------------------------- images
export const pullDialog = reactive({ open: false, ref: '', busy: false })

export async function pullImage() {
  const ref = pullDialog.ref.trim()
  if (!ref) return
  pullDialog.busy = true
  try {
    await apiFetch('/api/docker/images/pull', { method: 'POST', body: JSON.stringify({ image: ref }) })
    pullDialog.ref = ''
    pullDialog.open = false
    toast.success('Image pulled')
    await loadData()
  } catch (e) {
    toast.error(`Pull failed: ${e.message}`)
  } finally {
    pullDialog.busy = false
  }
}

// ---- Manual update check: asks the registries, downloads nothing, never runs on its own.
export const imageCheck = reactive({ lastChecked: 0, checking: false })

export async function checkImageUpdates() {
  if (imageCheck.checking) return
  imageCheck.checking = true
  const pt = toast.progress('Checking for image updates…')
  try {
    const csrf = await getCsrfHeader()
    const res = await fetch('/api/docker/image-updates/check', { method: 'POST', headers: { 'X-CSRF-Token': csrf } })
    if (!res.ok) {
      let msg = `Request failed (${res.status})`
      try { msg = (await res.json()).error || msg } catch { /* not JSON */ }
      throw new Error(msg)
    }
    // One JSON object per line: {total}, {done} per image, then {result} or {error}.
    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buf = ''
    let total = 0
    let result = null
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      buf += decoder.decode(value, { stream: true })
      let nl
      while ((nl = buf.indexOf('\n')) >= 0) {
        const line = buf.slice(0, nl).trim()
        buf = buf.slice(nl + 1)
        if (!line) continue
        const msg = JSON.parse(line)
        if (msg.error) throw new Error(msg.error)
        if (msg.total != null) total = msg.total
        if (msg.done != null && total) toast.update(pt, `Checking for image updates… ${msg.done} / ${total}`)
        if (msg.result) result = msg.result
      }
    }
    if (!result) throw new Error('The check was interrupted')
    imageCheck.lastChecked = result.lastChecked || imageCheck.lastChecked
    await loadData(true)
    let msg = result.available
      ? `${result.available} image update${result.available === 1 ? '' : 's'} available`
      : 'All images are up to date'
    if (result.failed) msg += ` · ${result.failed} could not be checked`
    toast.success(msg)
  } catch (e) {
    toast.error(`Check failed: ${e.message}`)
  } finally {
    toast.dismiss(pt)
    imageCheck.checking = false
  }
}

// Pull the newer version of a tag. Containers keep the old image until their project is updated.
export async function pullImageUpdate(img) {
  const tag = img.repoTags[0]
  const pt = toast.progress(`Pulling ${tag}…`)
  try {
    await apiFetch('/api/docker/images/pull', { method: 'POST', body: JSON.stringify({ image: tag }) })
    toast.success(`${tag} pulled. Update its Compose project to use it.`)
    await loadData(true)
  } catch (e) {
    toast.error(`Pull failed: ${e.message}`)
  } finally {
    toast.dismiss(pt)
  }
}

// "3 hours ago"; `nowTick` moves every minute so these labels stay current.
export const nowTick = ref(Date.now())
setInterval(() => { nowTick.value = Date.now() }, 60000)

export function timeAgo(ts) {
  if (!ts) return ''
  const sec = Math.max(0, Math.round(nowTick.value / 1000 - ts))
  if (sec < 60) return 'just now'
  const units = [[86400 * 30, 'month'], [86400, 'day'], [3600, 'hour'], [60, 'minute']]
  for (const [n, name] of units) {
    if (sec >= n) {
      const v = Math.floor(sec / n)
      return `${v} ${name}${v === 1 ? '' : 's'} ago`
    }
  }
  return 'just now'
}

export async function removeImage(img) {
  if (!(await confirmDialog({
    title: 'Delete image?',
    message: `"${img.repoTags[0]}" will be removed from this host.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/docker/images/${encodeURIComponent(img.id)}`, { method: 'DELETE' })
    toast.success('Image deleted')
    await loadData()
  } catch (e) {
    toast.error(`Could not delete image: ${e.message}`)
  }
}

export async function pruneImages() {
  if (!(await confirmDialog({
    title: 'Prune dangling images?',
    message: 'All unused dangling (<none>) images will be removed.',
    confirmText: 'Prune',
    danger: true,
  }))) return
  try {
    const res = await apiFetch('/api/docker/images/prune', { method: 'POST' })
    toast.success(`Pruned dangling images · freed ${formatBytes(res.reclaimed)}`)
    await loadData()
  } catch (e) {
    toast.error(`Prune failed: ${e.message}`)
  }
}

// ---------------------------------------------------------------- storage + cleanup
export const disk = ref(null)
export const diskError = ref('')
let diskLoading = false

export const DISK_KINDS = [
  { key: 'images', label: 'Images', color: '#60a5fa', prune: 'images', pruneLabel: 'Unused images', hint: 'Not used by any container' },
  { key: 'containers', label: 'Containers', color: '#a78bfa', prune: 'containers', pruneLabel: 'Stopped containers', hint: 'Their writable layers' },
  { key: 'volumes', label: 'Volumes', color: '#2dd4bf', prune: 'volumes', pruneLabel: 'Unused volumes', hint: 'Deletes the data stored in them', risky: true },
  { key: 'buildCache', label: 'Build Cache', color: '#f59e0b', prune: 'buildcache', pruneLabel: 'Build cache', hint: 'Rebuilt automatically when needed' },
]

export const diskTotal = computed(() => {
  if (!disk.value) return { size: 0, reclaimable: 0 }
  let size = 0
  let reclaimable = 0
  for (const k of DISK_KINDS) {
    size += disk.value[k.key]?.size || 0
    reclaimable += disk.value[k.key]?.reclaimable || 0
  }
  return { size, reclaimable }
})

export async function loadDiskUsage() {
  if (diskLoading) return
  diskLoading = true
  diskError.value = ''
  try {
    disk.value = await apiFetch('/api/docker/disk-usage')
  } catch (e) {
    diskError.value = e.message || 'Failed to read disk usage'
  } finally {
    diskLoading = false
  }
}

export const cleanup = reactive({
  open: false,
  busy: false,
  sel: { containers: true, images: true, buildcache: true, volumes: false },
})

export const cleanupTotal = computed(() => {
  if (!disk.value) return 0
  return DISK_KINDS.reduce((sum, k) => sum + (cleanup.sel[k.prune] ? disk.value[k.key]?.reclaimable || 0 : 0), 0)
})

export function openCleanup() {
  cleanup.sel = { containers: true, images: true, buildcache: true, volumes: false }
  cleanup.open = true
  loadDiskUsage()
}

export async function runCleanup() {
  const targets = Object.keys(cleanup.sel).filter((k) => cleanup.sel[k])
  if (!targets.length) return
  if (cleanup.sel.volumes && !(await confirmDialog({
    title: 'Delete unused volumes?',
    message: 'Data stored in volumes that no container uses will be deleted permanently.',
    confirmText: 'Delete Volumes',
    danger: true,
  }))) return
  cleanup.busy = true
  try {
    const res = await apiFetch('/api/docker/cleanup', { method: 'POST', body: JSON.stringify({ targets }) })
    cleanup.open = false
    if (res.errors?.length) toast.error(`Freed ${formatBytes(res.reclaimed)}, but some steps failed: ${res.errors.join('; ')}`)
    else toast.success(`Clean up finished · freed ${formatBytes(res.reclaimed)}`)
  } catch (e) {
    toast.error(`Clean up failed: ${e.message}`)
  } finally {
    cleanup.busy = false
    loadDiskUsage()
    loadData()
  }
}

// ---------------------------------------------------------------- networks
export const netDialog = reactive({ open: false, busy: false, name: '', subnet: '', gateway: '', internal: false })

export function openNewNetwork() {
  Object.assign(netDialog, { open: true, busy: false, name: '', subnet: '', gateway: '', internal: false })
}

export async function createNetwork() {
  if (netDialog.busy) return
  netDialog.busy = true
  const name = netDialog.name.trim()
  try {
    await apiFetch('/api/docker/networks', {
      method: 'POST',
      body: JSON.stringify({ name, subnet: netDialog.subnet, gateway: netDialog.gateway, internal: netDialog.internal, driver: 'bridge' }),
    })
    netDialog.open = false
    toast.success(`Network ${name} created`)
    await loadData()
  } catch (e) {
    toast.error(`Could not create network: ${e.message}`)
  } finally {
    netDialog.busy = false
  }
}

export async function removeNetwork(n) {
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
    toast.error(`Could not delete network: ${e.message}`)
  }
}

// ---------------------------------------------------------------- docker settings
export const showRootPicker = ref(false)

// Returns true when saved. A new Docker address is tried by the server first.
export async function saveDockerSettings({ root, host } = {}) {
  try {
    const data = await apiFetch('/api/docker/compose/settings', {
      method: 'PUT',
      body: JSON.stringify({
        defaultRoot: root ?? defaultComposeRoot.value,
        dockerHost: host ?? dockerHostInput.value,
      }),
    })
    defaultComposeRoot.value = data.defaultRoot
    dockerHostInput.value = data.dockerHost
    toast.success('Settings saved')
    loadData()
    return true
  } catch (e) {
    toast.error(e.message)
    return false
  }
}
