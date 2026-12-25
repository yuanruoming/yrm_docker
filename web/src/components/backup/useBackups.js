// State and actions of Settings › Backup and Docker › Compose › Import, shared by the page,
// the dialogs and the windows' buttons.
import { computed, reactive, ref } from 'vue'
import { apiFetch } from '../../lib/api'
import { chosenParts, newPick, newSchedule, schedulePick, scheduleProject } from '../../lib/backup'
import { confirmDialog } from '../../lib/confirm'
import { plural } from '../../lib/files'
import { toast } from '../../lib/toast'
import { loadData } from '../docker/useDocker'
import { chooseFolder } from '../files/useFiles'

export const loaded = ref(false)
export const loadError = ref('')
export const folder = ref({ path: '' })
export const projects = ref([])
export const saved = ref([]) // the backups in the folder
export const runs = ref([]) // how the last ones ended, newest first
export const failed = ref({}) // project dir → { name, error }
export const schedules = ref([])
export const sizes = reactive({}) // project dir → { part ID: bytes, -1 unknown }
export const job = ref(null)
export const picks = reactive({}) // project dir → see lib/backup.js
export const tab = ref('overview') // or 'manage'

export const running = computed(() => !!job.value?.running)
// With the projects of the schedule being edited that were deleted.
export const candidates = computed(() => {
  const gone = (creating.schedule?.projects || []).filter((s) => !projects.value.some((p) => p.dir === s.dir))
  return [...projects.value, ...gone.map((s) => ({ dir: s.dir, name: s.name, parts: [], deleted: true }))]
})
export const chosen = computed(() => candidates.value
  .filter((p) => picks[p.dir].on)
  .map((p) => ({ project: p, parts: chosenParts(p, picks[p.dir]) })))
export const usable = computed(() => !!folder.value.path && !folder.value.problem)

let loading = null
export function loadBackups() {
  loading ||= load().finally(() => { loading = null })
  return loading
}

async function load() {
  try {
    const data = await apiFetch('/api/backups')
    for (const p of data.projects) picks[p.dir] ||= newPick()
    folder.value = data.folder
    if (folder.value.problem === 'Backup folder unavailable') folder.value.problem = 'Folder unavailable'
    projects.value = data.projects
    saved.value = data.backups
    runs.value = data.runs
    failed.value = data.failed
    schedules.value = data.schedules
    loadError.value = ''
    loaded.value = true
    follow(data.job)
  } catch (e) {
    loadError.value = e.message
  }
}

// Counting files takes a while, so sizes arrive one project after another.
let measuring = false
async function measure() {
  if (measuring || running.value) return
  measuring = true
  try {
    for (const p of projects.value) {
      if (running.value) break
      if (!p.parts.length) continue
      try {
        sizes[p.dir] = (await apiFetch(`/api/backups/sizes?dir=${encodeURIComponent(p.dir)}`)).sizes
      } catch { /* shown as unknown */ }
    }
  } finally {
    measuring = false
  }
}

export async function changeFolder() {
  const path = await chooseFolder({ title: 'Save backups to…', confirm: 'Save Here', from: folder.value.path })
  if (!path) return
  try {
    await apiFetch('/api/backups/folder', { method: 'PUT', body: JSON.stringify({ path }) })
    await loadBackups()
  } catch (e) {
    toast.error(e.message)
  }
}

const names = (list) => (list.length > 3 ? plural(list.length, 'project') : list.join(', '))

// mode: once | schedule; when: the schedule in the form; schedule: the one being edited
export const creating = reactive({ open: false, busy: false, error: '', mode: 'once', when: newSchedule(), schedule: null })
function openDialog(schedule) {
  for (const p of projects.value) picks[p.dir] = newPick()
  for (const p of schedule?.projects || []) picks[p.dir] = schedulePick(p)
  const { id, on, days, time, keep } = schedule || newSchedule()
  Object.assign(creating, { open: true, busy: false, error: '', mode: schedule ? 'schedule' : 'once', when: { id, on, days, time, keep }, schedule })
  loadBackups().then(measure)
}
export const openNew = () => openDialog(null)
export const editSchedule = (s) => openDialog(s)

const putSchedule = (s) => apiFetch('/api/backups/schedules', { method: 'PUT', body: JSON.stringify(s) })

export async function saveSchedule() {
  if (creating.busy || !chosen.value.length) return
  creating.busy = true
  creating.error = ''
  try {
    await putSchedule({ ...creating.when, projects: chosen.value.map((c) => scheduleProject(c.project, picks[c.project.dir])) })
    creating.open = false
    tab.value = 'manage'
    toast.success('Schedule saved')
    await loadBackups()
  } catch (e) {
    creating.error = e.message
  } finally {
    creating.busy = false
  }
}

async function change(request) {
  try {
    await request()
  } catch (e) {
    toast.error(e.message)
  }
  await loadBackups()
}

export function toggleSchedule(s) {
  s.on = !s.on
  return change(() => putSchedule(s))
}

export async function deleteSchedule(s) {
  if (await confirmDialog({ title: 'Delete this schedule?', message: 'Its backups stay in the backup folder.', confirmText: 'Delete', danger: true })) {
    await change(() => apiFetch(`/api/backups/schedules/${s.id}`, { method: 'DELETE' }))
  }
}

export const runSchedule = (s) => change(async () => {
  const res = await apiFetch(`/api/backups/schedules/${s.id}/run`, { method: 'POST' })
  tab.value = 'overview'
  if (res.job?.running) follow(res.job)
})

export async function startBackup() {
  if (!usable.value || running.value || creating.busy || !chosen.value.length) return
  creating.busy = true
  creating.error = ''
  try {
    const res = await apiFetch('/api/backups', {
      method: 'POST',
      body: JSON.stringify({ projects: chosen.value.map((c) => ({ dir: c.project.dir, parts: c.parts.map((p) => p.id) })) }),
    })
    creating.open = false
    tab.value = 'overview'
    follow(res.job)
  } catch (e) {
    creating.error = e.message
  } finally {
    creating.busy = false
  }
}

// ---- Import ----
export const importing = reactive({ open: false, folder: '', query: '', backup: null, plan: null, config: true, data: true, extra: [], keep: false, busy: false, error: '' })
export const importRunning = computed(() => running.value && job.value.kind === 'restore')

export function openImport() {
  Object.assign(importing, { open: true, folder: '', query: '', backup: null, plan: null, error: '' })
  loadBackups()
}

export async function pickBackup(b) {
  Object.assign(importing, { backup: b, plan: null, config: true, data: true, extra: [], keep: false, busy: false, error: '' })
  try {
    const plan = await apiFetch(`/api/backups/contents?path=${encodeURIComponent(b.path)}`)
    if (importing.backup === b) Object.assign(importing, { plan, config: plan.config, data: dataParts(plan).length > 0 })
  } catch (e) {
    if (importing.backup === b) importing.error = e.message
  }
}

// The project's own data; what lies outside its folder is chosen one by one.
export const dataParts = (plan) => plan.parts.filter((p) => !p.optional && !p.problem)

export async function startImport() {
  const b = importing.backup
  if (!importing.plan || importing.busy || running.value) return
  importing.busy = true
  importing.error = ''
  try {
    const parts = [...(importing.data ? dataParts(importing.plan).map((p) => p.id) : []), ...importing.extra]
    const res = await apiFetch('/api/backups/restore', {
      method: 'POST',
      body: JSON.stringify({ path: b.path, config: importing.config, parts, backupFirst: importing.keep }),
    })
    follow(res.job)
  } catch (e) {
    importing.error = e.message
  } finally {
    importing.busy = false
  }
}

export const canceling = ref(false)
export async function cancelBackup() {
  canceling.value = true
  try {
    await apiFetch('/api/backups/job', { method: 'DELETE' })
  } catch (e) {
    canceling.value = false
    toast.error(e.message)
  }
}

// The backup runs on the server; this goes on when the window is closed.
let following = ''
async function follow(next) {
  if (!next?.running || following === next.id) return
  following = next.id
  job.value = next
  canceling.value = false
  while (job.value?.running) {
    await new Promise((r) => setTimeout(r, 1000))
    try {
      const now = (await apiFetch('/api/backups/job')).job
      if (now?.id !== following) {
        job.value = null
        importing.open = false
        toast.error('The backup or import was interrupted by a restart of the panel.')
        break
      }
      job.value = now
    } catch (e) {
      if (e.status === 401) { job.value = null; following = ''; return }
      // The proxy in front of the panel may be what is being backed up.
    }
  }
  following = ''
  canceling.value = false
  if (job.value) (job.value.kind === 'restore' ? reportImport : report)(job.value.items)
  loadBackups()
}

function reportImport([i]) {
  importing.open = false
  if (i.state === 'done') toast.success(`${i.name} imported`, { name: i.name })
  else if (i.state === 'failed') toast.error(`Could not import ${i.name}: ${i.error}`, { duration: 12000 })
  else toast.info('Import canceled. Nothing was changed.')
  loadData(true)
}

function report(items) {
  const done = items.filter((i) => i.state === 'done').map((i) => i.name)
  for (const i of items) if (i.state === 'failed') toast.error(`Backup of ${i.name} failed: ${i.error}`, { duration: 12000 })
  if (done.length) toast.success(`Backup of ${names(done)} finished`)
  else if (items.some((i) => i.state === 'canceled')) toast.info('Backup canceled')
}
