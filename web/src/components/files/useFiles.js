import { computed, reactive, ref, watch } from 'vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import {
  archiveName, deleteMessage, isArchive, joinPath, parentPath, plural, rootLabel, rootOf, sortItems, usedByMessage,
} from '../../lib/files'
import { toast } from '../../lib/toast'
import { askConflicts, namesIn } from './conflicts'
import { changed, startJob } from './jobs'

export const roots = ref([]) // [{ path, available }]
export const path = ref('')
export const items = ref([])
export const writable = ref(false)
export const loaded = ref(false)
export const listError = ref('')
export const sort = reactive({ key: 'name', desc: false })

export const sorted = computed(() => sortItems(items.value, sort.key, sort.desc))
export const activeRoot = computed(() => rootOf(path.value, roots.value.map((r) => r.path)))
export const labelOf = (root) => rootLabel(root, roots.value.map((r) => r.path))
export const nameOf = (dir) => (dir === rootOf(dir, roots.value.map((r) => r.path)) ? labelOf(dir) : dir.slice(dir.lastIndexOf('/') + 1))

export function sortBy(key) {
  if (sort.key === key) sort.desc = !sort.desc
  else Object.assign(sort, { key, desc: key !== 'name' }) // newest / largest first
}

// ---- Selection ----
export const selected = ref(new Set()) // names
export const cursor = ref('') // the item the keyboard is on
export const reveal = ref({ name: '' }) // replaced to scroll an item into view (never for the mouse)
let anchor = '' // where a Shift selection starts
let touched = false // selected something since the last job was started
export const selection = computed(() => sorted.value.filter((i) => selected.value.has(i.name)))

function choose(names) {
  selected.value = new Set(names)
  cursor.value = anchor = names[0] || ''
  reveal.value = { name: cursor.value }
}

export function select(name) {
  touched = true
  selected.value = new Set(name ? [name] : [])
  cursor.value = anchor = name || ''
}

export function toggle(name) {
  touched = true
  const next = new Set(selected.value)
  if (!next.delete(name)) next.add(name)
  selected.value = next
  cursor.value = anchor = name
}

export function selectTo(name) {
  touched = true
  const names = sorted.value.map((i) => i.name)
  const from = Math.max(0, names.indexOf(anchor))
  const to = names.indexOf(name)
  selected.value = new Set(names.slice(Math.min(from, to), Math.max(from, to) + 1))
  cursor.value = name
}

export function toggleAll() {
  touched = true
  if (selected.value.size === items.value.length) choose([])
  else selected.value = new Set(items.value.map((i) => i.name))
}

// ---- Back / forward ----
const visited = ref([])
const at = ref(-1)
export const canBack = computed(() => at.value > 0)
export const canForward = computed(() => at.value < visited.value.length - 1)

function visit(dir) {
  if (visited.value[at.value] === dir) return
  visited.value = [...visited.value.slice(0, at.value + 1), dir].slice(-100)
  at.value = visited.value.length - 1
}

export function step(by) {
  const dir = visited.value[at.value + by]
  if (!dir) return
  at.value += by
  // Going back to the parent: the folder you were in is selected.
  openFolder(dir, parentPath(path.value) === dir ? path.value.slice(dir.length + 1) : '')
}

export function forgetVisited() {
  visited.value = path.value ? [path.value] : []
  at.value = visited.value.length - 1
}

// ---- Loading ----
let request = 0

// The old list stays until the new one is here, so moving around never flashes.
export async function openFolder(dir, name = '') {
  const mine = ++request
  visit(dir)
  try {
    const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(dir)}`)
    if (mine !== request) return
    const moved = path.value !== dir
    path.value = dir
    items.value = data.items
    writable.value = data.writable
    listError.value = ''
    if (name || moved) {
      choose(name ? [name] : [])
    } else {
      const names = new Set(data.items.map((i) => i.name))
      selected.value = new Set([...selected.value].filter((n) => names.has(n)))
    }
  } catch (e) {
    if (mine !== request) return
    path.value = dir
    items.value = []
    writable.value = false
    listError.value = e.message
    choose([])
  } finally {
    if (mine === request) loaded.value = true
  }
}

export async function refresh(name) {
  if (path.value) return openFolder(path.value, name)
  try {
    const data = await apiFetch('/api/files/roots')
    roots.value = data.roots
    const first = data.roots.find((r) => r.available) || data.roots[0]
    if (first) await openFolder(first.path)
    else loaded.value = true
  } catch (e) {
    listError.value = e.message
    loaded.value = true
  }
}

export function goUp() {
  if (path.value && path.value !== activeRoot.value) {
    const name = path.value.slice(path.value.lastIndexOf('/') + 1)
    openFolder(parentPath(path.value), name)
  }
}

// The result of a job is selected when it is done, unless you are busy with something else.
function run(request) {
  touched = false
  return startJob(request)
}

// Many small files can finish within a second: reload at most twice per second.
let reloadTimer = 0
let reloadSelect = ''
watch(changed, ({ dirs, select: name }) => {
  if (!dirs.includes(path.value)) return
  if (dirs.at(-1) === path.value) reloadSelect = name || reloadSelect
  if (reloadTimer) return
  reloadTimer = setTimeout(() => {
    reloadTimer = 0
    refresh(touched ? '' : reloadSelect)
    reloadSelect = ''
  }, 400)
}, { flush: 'sync' })

// ---- Open / download ----
const isFile = (item) => !item.dir && !item.broken && !item.special
const readable = (item) => !item.broken && !item.special
const fullPath = (item) => joinPath(path.value, item.name)

function follow(href) {
  const a = document.createElement('a')
  a.href = href
  a.download = ''
  a.click()
}

// One file comes as it is, anything else as a ZIP.
export async function download(list) {
  if (list.length === 1 && isFile(list[0])) {
    follow(`/api/files/download?path=${encodeURIComponent(fullPath(list[0]))}`)
    return
  }
  try {
    const { id } = await apiFetch('/api/files/zip', { method: 'POST', body: JSON.stringify({ paths: list.map(fullPath) }) })
    follow(`/api/files/zip/${id}`)
  } catch (e) {
    toast.error(`Could not download: ${e.message}`)
  }
}

export function openItem(item) {
  if (item.broken) return
  if (item.dir) openFolder(fullPath(item))
  else if (isFile(item)) download([item])
}

// ---- What the selection allows ----
export const can = {
  download: (list) => list.length > 0 && list.every(readable),
  copy: (list) => list.length > 0 && list.every((i) => !i.special),
  remove: (list) => list.length > 0 && list.every((i) => !i.locked), // also move
  rename: (list) => list.length === 1 && !list[0].locked,
  compress: (list) => writable.value && can.download(list),
  extract: (list) => writable.value && list.length > 0 && list.every((i) => isFile(i) && isArchive(i.name)),
}

// ---- New folder / rename / compress (same dialog) ----
export const nameDialog = reactive({ open: false, mode: 'folder', items: [], dir: '', name: '', busy: false, error: '' })

function openNameDialog(mode, list, name) {
  Object.assign(nameDialog, { open: true, mode, items: list, dir: path.value, name, busy: false, error: '' })
}
export const openNewFolder = () => openNameDialog('folder', [], '')
export const openRename = (item) => openNameDialog('rename', [item], item.name)
export const openCompress = (list) => openNameDialog('compress', list, archiveName(list, nameOf(path.value)))

export async function submitName() {
  const d = nameDialog
  let name = d.name.trim()
  if (d.busy) return
  if (d.mode === 'rename' && name === d.items[0].name) {
    d.open = false
    return
  }
  if (d.mode === 'compress' && !/\.zip$/i.test(name)) name += '.zip'
  d.busy = true
  d.error = ''
  try {
    if (d.mode === 'compress') {
      await run({ kind: 'compress', items: d.items.map((i) => ({ path: joinPath(d.dir, i.name) })), dest: d.dir, name })
      d.open = false
      return
    }
    const [url, body] = d.mode === 'rename'
      ? ['/api/files/rename', { path: joinPath(d.dir, d.items[0].name), name }]
      : ['/api/files/mkdir', { dir: d.dir, name }]
    await apiFetch(url, { method: 'POST', body: JSON.stringify(body) })
    d.open = false
    if (d.dir === path.value) refresh(name)
  } catch (e) {
    d.error = e.message
  } finally {
    d.busy = false
  }
}

export async function extract(list) {
  try {
    await run({ kind: 'extract', items: list.map((i) => ({ path: fullPath(i) })), dest: path.value })
  } catch (e) {
    toast.error(`Could not extract: ${e.message}`)
  }
}

// ---- Copy to / move to ----
export const destDialog = reactive({ open: false, kind: 'copy', items: [], from: '' })

export function openDest(kind, list) {
  Object.assign(destDialog, { open: true, kind, items: list, from: path.value })
}

const summarize = (paths, usersOnly = false) =>
  apiFetch('/api/files/summary', { method: 'POST', body: JSON.stringify({ paths, usersOnly }) })

export async function transfer(dest) {
  const { kind, items: list, from } = destDialog
  destDialog.open = false
  const what = list.length === 1 ? `"${list[0].name}"` : plural(list.length, 'item')
  try {
    if (kind === 'move') {
      const { usedBy } = await summarize(list.map((i) => joinPath(from, i.name)), true)
      if (usedBy.length && !(await confirmDialog({
        title: `Move ${what}?`, message: usedByMessage(usedBy), confirmText: 'Move', danger: true,
      }))) return
    }
    const taken = dest === from ? null : await namesIn(dest)
    const answers = taken ? await askConflicts(list.map((i) => ({ ...i, taken: taken.get(i.name) }))) : list.map(() => 'keep')
    const chosen = list
      .map((i, n) => ({ path: joinPath(from, i.name), conflict: answers[n] }))
      .filter((i) => i.conflict !== 'skip')
    if (chosen.length) await run({ kind, items: chosen, dest })
  } catch (e) {
    toast.error(`Could not ${kind} ${what}: ${e.message}`)
  }
}

// ---- Delete ----
let deleting = false

export async function deleteItems(list) {
  if (deleting || !can.remove(list)) return
  deleting = true
  const dir = path.value
  const paths = list.map(fullPath)
  const one = list.length === 1
  const what = one ? list[0].name : plural(list.length, 'item')
  let pending = 0
  const slow = setTimeout(() => { pending = toast.progress(`Checking ${what}…`) }, 400)
  try {
    const { summary, usedBy } = await summarize(paths)
    clearTimeout(slow)
    toast.dismiss(pending)
    if (!(await confirmDialog({
      title: one ? `Delete "${what}"?` : `Delete ${what}?`,
      message: deleteMessage(summary, usedBy),
      confirmText: 'Delete',
      danger: true,
    }))) return
    pending = toast.progress(`Deleting ${what}…`)
    await apiFetch('/api/files/delete', { method: 'POST', body: JSON.stringify({ paths }) })
    toast.success(`${what} deleted`)
  } catch (e) {
    toast.error(`Could not delete ${what}: ${e.message}`)
  } finally {
    clearTimeout(slow)
    toast.dismiss(pending)
    deleting = false
    if (dir === path.value) refresh()
  }
}

// ---- Menus ----
// What is not in the toolbar.
export function moreItems(list) {
  return [
    can.copy(list) && { label: 'Copy to…', icon: 'copy', action: () => openDest('copy', list) },
    can.remove(list) && can.copy(list) && { label: 'Move to…', icon: 'move', action: () => openDest('move', list) },
    can.rename(list) && { label: 'Rename…', icon: 'edit', action: () => openRename(list[0]) },
    { sep: true },
    can.compress(list) && { label: 'Compress…', icon: 'archive', action: () => openCompress(list) },
    can.extract(list) && { label: 'Extract', icon: 'extract', action: () => extract(list) },
  ]
}

export function itemMenu(list) {
  return [
    list.length === 1 && list[0].dir && { label: 'Open', icon: 'folder', action: () => openItem(list[0]) },
    can.download(list) && { label: 'Download', icon: 'pull', action: () => download(list) },
    { sep: true },
    ...moreItems(list),
    { sep: true },
    can.remove(list) && { label: 'Delete…', icon: 'trash', danger: true, action: () => deleteItems(list) },
  ]
}
