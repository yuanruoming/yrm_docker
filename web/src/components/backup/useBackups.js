// State and actions of Settings › Backup, shared by the page, its dialogs and the window's buttons.
import { computed, reactive, ref } from 'vue'
import { apiFetch } from '../../lib/api'
import { chosenParts, newPick } from '../../lib/backup'
import { confirmDialog } from '../../lib/confirm'
import { fileTime, plural } from '../../lib/files'
import { toast } from '../../lib/toast'
import { chooseFolder } from '../files/useFiles'

export const loaded = ref(false)
export const loadError = ref('')
export const folder = ref({ path: '' })
export const projects = ref([])
export const saved = ref([]) // the backups in the folder
export const sizes = reactive({}) // project dir → { part ID: bytes, -1 unknown }
export const job = ref(null)
export const picks = reactive({}) // project dir → see lib/backup.js

const KEY = 'yrm_docker_backup'
function remembered() {
  try { return JSON.parse(localStorage.getItem(KEY)) || {} } catch { return {} }
}

export const running = computed(() => !!job.value?.running)
export const chosen = computed(() => projects.value
  .map((p) => ({ project: p, config: picks[p.dir].config, parts: chosenParts(p, picks[p.dir]) }))
  .filter((c) => c.config || c.parts.length))
export const usable = computed(() => !!folder.value.path && !folder.value.problem)
export const viewed = ref(null) // project whose backups are shown
export const backupsOf = (dir) => saved.value.filter((b) => b.dir === dir)

let loading = null
export function loadBackups() {
  loading ||= load().finally(() => { loading = null })
  return loading
}

async function load() {
  try {
    const data = await apiFetch('/api/backups')
    const before = remembered()
    for (const p of data.projects) picks[p.dir] ||= { ...newPick(), ...before[p.dir] }
    folder.value = data.folder
    projects.value = data.projects
    saved.value = data.backups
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

export const creating = reactive({ open: false, busy: false, error: '' })
export function openNew() {
  Object.assign(creating, { open: true, busy: false, error: '' })
  loadBackups().then(measure)
}

export async function startBackup() {
  if (!usable.value || running.value || creating.busy || !chosen.value.length) return
  creating.busy = true
  creating.error = ''
  localStorage.setItem(KEY, JSON.stringify({ ...remembered(), ...picks }))
  try {
    const res = await apiFetch('/api/backups', {
      method: 'POST',
      body: JSON.stringify({ projects: chosen.value.map((c) => ({ dir: c.project.dir, config: c.config, parts: c.parts.map((p) => p.id) })) }),
    })
    creating.open = false
    follow(res.job)
  } catch (e) {
    creating.error = e.message
  } finally {
    creating.busy = false
  }
}

// ---- Restore ----
export const restore = reactive({ backup: null, plan: null, config: false, parts: [], first: true, busy: false, error: '' })

export async function openRestore(b) {
  Object.assign(restore, { backup: b, plan: null, config: false, parts: [], first: true, busy: false, error: '' })
  try {
    const plan = await apiFetch(`/api/backups/contents?path=${encodeURIComponent(b.path)}`)
    if (restore.backup !== b) return
    Object.assign(restore, { plan, config: !plan.config.problem, parts: plan.parts.filter((p) => !p.problem && !p.optional).map((p) => p.id) })
  } catch (e) {
    if (restore.backup === b) restore.error = e.message
  }
}

export function closeRestore() {
  restore.backup = null
}

export async function startRestore() {
  const b = restore.backup
  if (!b || !restore.plan || restore.busy || running.value) return
  restore.busy = true
  restore.error = ''
  try {
    const res = await apiFetch('/api/backups/restore', {
      method: 'POST',
      body: JSON.stringify({ path: b.path, config: restore.config, parts: restore.parts, backupFirst: restore.first && restore.plan.exists }),
    })
    closeRestore()
    viewed.value = null
    follow(res.job)
  } catch (e) {
    restore.error = e.message
  } finally {
    restore.busy = false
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
        toast.error('The backup or restore was interrupted by a restart of the panel.')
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
  if (job.value) (job.value.kind === 'restore' ? reportRestore : report)(job.value.items)
  loadBackups()
}

function reportRestore([i]) {
  if (i.state === 'done') toast.success(i.running ? `${i.name} restored` : `${i.name} restored. It is not running.`, { name: i.name })
  else if (i.state === 'failed') toast.error(`Could not restore ${i.name}: ${i.error}`, { duration: 12000 })
  else toast.info('Restore canceled. Nothing was changed.')
}

function report(items) {
  const done = items.filter((i) => i.state === 'done').map((i) => i.name)
  for (const i of items) if (i.state === 'failed') toast.error(`Could not back up ${i.name}: ${i.error}`, { duration: 12000 })
  if (done.length) toast.success(`${names(done)} backed up`)
  else if (items.some((i) => i.state === 'canceled')) toast.info('Backup canceled')
}

export async function deleteBackup(b) {
  if (!(await confirmDialog({
    title: `Delete this backup of ${b.project}?`,
    message: `${fileTime(b.created * 1000)}\nThis cannot be undone.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch('/api/backups/delete', { method: 'POST', body: JSON.stringify({ path: b.path }) })
    toast.success(`Backup of ${b.project} deleted`, { name: b.project })
  } catch (e) {
    toast.error(`Could not delete the backup: ${e.message}`)
  }
  loadBackups()
}

export const downloadUrl = (b) => `/api/backups/download?path=${encodeURIComponent(b.path)}`
