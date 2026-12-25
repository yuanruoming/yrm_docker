import { computed, reactive, ref, watch } from 'vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog, noticeDialog } from '../../lib/confirm'
import {
  archiveName, deleteMessage, fileIcon, isArchive, isWithin, joinPath, parentPath, plural, rootLabel, rootOf, mayBeText, sortItems, usedByMessage, viewKind,
} from '../../lib/files'
import { isPhone } from '../../lib/phone'
import { toast } from '../../lib/toast'
import { askConflicts, namesIn } from './conflicts'
import { changed, startJob } from './jobs'
import { favoriteItem, favorites, loadFavorites } from './favorites'
import { found, runSearch, search, searching, stopSearch } from './search'
import { loadText, openViewer, textFile } from './viewer'

export const roots = ref([]) // [{ path, available }]
export const path = ref('') // the folder that is open
export const loaded = ref(false)
export const listError = ref('')
export const sort = reactive({ key: 'name', desc: false })

const VIEW_KEY = 'yrm_files_view'
export const layout = ref(localStorage.getItem(VIEW_KEY) === 'grid' ? 'grid' : 'list')

export function setLayout(name) {
  layout.value = name
  localStorage.setItem(VIEW_KEY, name)
  keepVisibleSelection()
}

// Only the desktop list expands folders in place.
const nested = computed(() => layout.value === 'list' && !isPhone.value)

// The open folder and the ones expanded in it: path → { items, writable }.
// Items carry their own `path` and `parent`.
const folders = ref(new Map())
export const isExpanded = (dir) => folders.value.has(dir)
export const items = computed(() => folders.value.get(path.value)?.items || [])
export const writable = computed(() => !!folders.value.get(path.value)?.writable)

// What is shown, top to bottom; `depth` is the indentation.
export const rows = computed(() => {
  if (searching.value) return sortItems(found.value, sort.key, sort.desc).map((item) => ({ ...item, depth: 0 }))
  const out = []
  const add = (dir, depth) => {
    for (const item of sortItems(folders.value.get(dir).items, sort.key, sort.desc)) {
      out.push({ ...item, depth })
      if (nested.value && item.dir && folders.value.has(item.path)) add(item.path, depth + 1)
    }
  }
  if (folders.value.has(path.value)) add(path.value, 0)
  return out
})

const rootPaths = () => roots.value.map((r) => r.path)
export const activeRoot = computed(() => rootOf(path.value, rootPaths()))
export const labelOf = (root) => rootLabel(root, rootPaths())
const nameOf = (dir) => (dir === rootOf(dir, rootPaths()) ? labelOf(dir) : dir.slice(dir.lastIndexOf('/') + 1))

export function sortBy(key) {
  if (sort.key === key) sort.desc = !sort.desc
  else Object.assign(sort, { key, desc: key !== 'name' }) // newest / largest first
}

// ---- Selection ----
// Several items can only be selected within one folder, never across expanded ones.
export const selected = ref(new Set()) // paths
export const cursor = ref('') // the item the keyboard is on
export const reveal = ref({ path: '' }) // replaced to scroll an item into view (never for the mouse)
let anchor = '' // where a Shift selection starts
let touched = false // selected something since the last job was started
export const selection = computed(() => rows.value.filter((i) => selected.value.has(i.path)))

const siblings = (item) => rows.value.filter((i) => i.parent === item.parent)

// What is not shown must not stay selected.
function keepVisibleSelection() {
  const there = new Set(rows.value.map((i) => i.path))
  selected.value = new Set([...selected.value].filter((p) => there.has(p)))
}

function choose(target) {
  selected.value = new Set(target ? [target] : [])
  cursor.value = anchor = target
  reveal.value = { path: target }
}

export function select(item) {
  touched = true
  selected.value = new Set(item ? [item.path] : [])
  cursor.value = anchor = item?.path || ''
}

export function toggle(item) {
  if (selection.value.some((i) => i.parent !== item.parent)) return select(item)
  touched = true
  const next = new Set(selected.value)
  if (!next.delete(item.path)) next.add(item.path)
  selected.value = next
  cursor.value = anchor = item.path
}

export function selectTo(item) {
  const list = siblings(item).map((i) => i.path)
  const from = list.indexOf(anchor)
  if (from < 0) return select(item)
  touched = true
  const to = list.indexOf(item.path)
  selected.value = new Set(list.slice(Math.min(from, to), Math.max(from, to) + 1))
  cursor.value = item.path
}

// Everything in the folder of the current selection, or in the open one.
export function selectAll() {
  touched = true
  const first = selection.value[0] || rows.value[0]
  const list = first ? siblings(first) : []
  selected.value = new Set(list.map((i) => i.path))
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
  openFolder(dir, parentPath(path.value) === dir ? path.value : '')
}

export function forgetVisited() {
  visited.value = path.value ? [path.value] : []
  at.value = visited.value.length - 1
}

// ---- Loading ----
async function load(dir) {
  const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(dir)}`)
  return { writable: data.writable, items: data.items.map((i) => ({ ...i, path: joinPath(dir, i.name), parent: dir })) }
}

let request = 0

// The old list stays until the new one is here, so moving around never flashes.
// target: path of an item to select.
export function openFolder(dir, target = '') {
  stopSearch()
  return showFolder(dir, target)
}

async function showFolder(dir, target = '') {
  const mine = ++request
  const moved = path.value !== dir
  visit(dir)
  const expanded = moved ? [] : [...folders.value.keys()].filter((d) => d !== dir)
  try {
    const [main, ...rest] = await Promise.all([load(dir), ...expanded.map((d) => load(d).catch(() => null))])
    if (mine !== request) return
    const next = new Map([[dir, main]])
    if (!moved) {
      for (const [d, old] of folders.value) {
        const i = expanded.indexOf(d)
        const fresh = i < 0 ? old : rest[i] // expanded meanwhile, or gone
        if (d !== dir && fresh) next.set(d, fresh)
      }
    }
    folders.value = next
    path.value = dir
    listError.value = ''
    if (target || moved) {
      choose(target)
    } else {
      keepVisibleSelection()
    }
  } catch (e) {
    if (mine !== request) return
    path.value = dir
    folders.value = new Map([[dir, { items: [], writable: false }]])
    listError.value = e.message
    choose('')
  } finally {
    if (mine === request) loaded.value = true
  }
}

export async function refresh(target) {
  if (favorites.value.length) loadFavorites()
  if (searching.value) {
    await Promise.all([showFolder(path.value), runSearch(path.value, true)])
    keepVisibleSelection()
    return
  }
  if (path.value) return showFolder(path.value, target)
  await loadRoots()
  const first = roots.value.find((r) => r.available) || roots.value[0]
  if (first) await openFolder(first.path)
}

export async function loadRoots() {
  loadFavorites()
  try {
    roots.value = (await apiFetch('/api/files/roots')).roots
    listError.value = ''
  } catch (e) {
    listError.value = e.message
  } finally {
    loaded.value = true
  }
}

// Called while typing; the search itself waits for a pause.
let typing = 0
export function searchFor(text) {
  clearTimeout(typing)
  if (!text.trim()) return leaveSearch()
  if (!searching.value) choose('')
  Object.assign(search, { text, running: true })
  typing = setTimeout(() => {
    if (!searching.value) return // left meanwhile
    choose('')
    runSearch(path.value)
  }, 300)
}

export function leaveSearch() {
  clearTimeout(typing)
  if (!searching.value) return
  choose('')
  stopSearch()
}

export function goUp() {
  if (searching.value) return leaveSearch()
  if (path.value && path.value !== activeRoot.value) openFolder(parentPath(path.value), path.value)
}

export async function expand(item) {
  const open = path.value
  try {
    const content = await load(item.path)
    if (path.value === open) folders.value = new Map(folders.value).set(item.path, content)
  } catch (e) {
    toast.error(`Could not open ${item.name}: ${e.message}`)
  }
}

export function collapse(item) {
  const inside = (p) => p !== item.path && isWithin(p, item.path)
  folders.value = new Map([...folders.value].filter(([d]) => d !== item.path && !inside(d)))
  // What is hidden now must not stay selected.
  if ([...selected.value].some(inside)) select(item)
}

// The result of a job is selected when it is done, unless you are busy with something else.
function run(request) {
  if (isPhone.value) select() // ends selecting
  touched = false
  return startJob(request)
}

// Many small files can finish within a second: reload at most twice per second.
let reloadTimer = 0
let reloadSelect = ''
watch(changed, ({ dirs, select: target }) => {
  if (!searching.value && !dirs.some((d) => folders.value.has(d))) return
  if (target && folders.value.has(parentPath(target))) reloadSelect = target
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

function follow(href) {
  const a = document.createElement('a')
  a.href = href
  a.download = ''
  a.click()
}

// One file comes as it is, anything else as a ZIP.
export async function download(list) {
  if (list.length === 1 && isFile(list[0])) {
    follow(`/api/files/download?path=${encodeURIComponent(list[0].path)}`)
    return
  }
  try {
    const { id } = await apiFetch('/api/files/zip', { method: 'POST', body: JSON.stringify({ paths: list.map((i) => i.path) }) })
    follow(`/api/files/zip/${id}`)
  } catch (e) {
    toast.error(`Could not download: ${e.message}`)
  }
}

// Text is read before the window opens: what is not text, or too long, never gets one.
// asText: asked for with "Open as Text", so there is nothing to download instead.
let opening = null
async function openText(item, asText = false) {
  const { name } = item
  const mine = opening = {}
  let pending = 0
  const slow = setTimeout(() => { pending = toast.progress(`Opening ${name}…`, { name }) }, 400)
  try {
    const text = await loadText(item)
    if (mine !== opening) return toast.dismiss(pending)
    textFile.value = text
    openViewer('text', item, [item])
    toast.dismiss(pending)
  } catch (e) {
    if (mine !== opening) return toast.dismiss(pending)
    const why = { 413: 'is over 2 MB', 415: 'is not text' }[e.status]
    if (!why) return toast.error(`Could not open ${name}: ${e.message}`, { name, replace: pending })
    if (asText) return toast.error(`${name} ${why}`, { name, replace: pending })
    toast.success(`${name} ${why}, downloading`, { name, replace: pending })
    download([item])
  } finally {
    clearTimeout(slow)
  }
}

export function openItem(item) {
  if (item.broken) return
  const kind = viewKind(item)
  if (item.dir) openFolder(item.path)
  else if (kind === 'text') openText(item)
  else if (kind) openViewer(kind, item, (searching.value ? rows.value : siblings(item)).filter((i) => viewKind(i) === kind))
  else if (isFile(item)) download([item])
}

// ---- What the selection allows ----
const canWriteNextTo = (list) => list.length > 0 && !!(list[0].writable ?? folders.value.get(list[0].parent)?.writable)

export const can = {
  download: (list) => list.length > 0 && list.every(readable),
  copy: (list) => list.length > 0 && list.every((i) => !i.special),
  remove: (list) => list.length > 0 && list.every((i) => !i.locked), // also move
  rename: (list) => list.length === 1 && !list[0].locked,
  compress: (list) => canWriteNextTo(list) && can.download(list),
  extract: (list) => canWriteNextTo(list) && list.every((i) => isFile(i) && isArchive(i.name)),
}

// ---- In use by a running container: no move, rename or delete ----
const summarize = (paths, usersOnly = false) =>
  apiFetch('/api/files/summary', { method: 'POST', body: JSON.stringify({ paths, usersOnly }) })

const showInUse = (list, usedBy) =>
  noticeDialog(list.length === 1 ? `"${list[0].name}" is in use` : 'Some items are in use', usedByMessage(usedBy))

// Asked before a dialog opens. The server checks again when the change is made.
async function inUse(list) {
  try {
    const { usedBy } = await summarize(list.map((i) => i.path), true)
    if (usedBy.length) showInUse(list, usedBy)
    return usedBy.length > 0
  } catch (e) {
    toast.error(e.message)
    return true
  }
}

// ---- New folder / rename / compress (same dialog) ----
export const nameDialog = reactive({ open: false, mode: 'folder', items: [], dir: '', readOnly: false, name: '', busy: false, error: '' })

function openNameDialog(mode, list, name, dir = list[0]?.parent) {
  Object.assign(nameDialog, { open: true, mode, items: list, dir, readOnly: false, name, busy: false, error: '' })
}
const acceptsNew = (list) => list.length === 1 && list[0].dir && !list[0].broken && !list[0].readOnly

// dir is only where the dialog starts: another folder can be chosen in it.
export function openNewFolder(dir) {
  const list = selection.value
  openNameDialog('folder', [], '', dir || (acceptsNew(list) ? list[0].path : path.value))
}
export async function openRename(item) {
  if (!(await inUse([item]))) openNameDialog('rename', [item], item.name)
}
export const openCompress = (list) => openNameDialog('compress', list, archiveName(list, nameOf(list[0].parent)))

// Expands the folders down to a new item, or goes there when it is outside the open folder.
function showItem(dir, name) {
  const here = dir === path.value || (nested.value && isWithin(dir, path.value))
  if (here) {
    const next = new Map(folders.value)
    for (let p = dir; !next.has(p); p = parentPath(p)) next.set(p, { items: [], writable: true })
    folders.value = next
  }
  openFolder(here ? path.value : dir, joinPath(dir, name))
}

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
      await run({ kind: 'compress', items: d.items.map((i) => ({ path: i.path })), dest: d.dir, name })
      d.open = false
      return
    }
    const [url, body] = d.mode === 'rename'
      ? ['/api/files/rename', { path: d.items[0].path, name }]
      : ['/api/files/mkdir', { dir: d.dir, name }]
    await apiFetch(url, { method: 'POST', body: JSON.stringify(body) })
    d.open = false
    if (favorites.value.length) loadFavorites() // one of them may have the new name
    if (d.mode === 'rename' && searching.value) refresh()
    else showItem(d.dir, name)
  } catch (e) {
    d.error = e.message
  } finally {
    d.busy = false
  }
}

export async function extract(list) {
  try {
    await run({ kind: 'extract', items: list.map((i) => ({ path: i.path })), dest: list[0].parent })
  } catch (e) {
    toast.error(`Could not extract: ${e.message}`)
  }
}

// ---- Copy to / move to ----
export const destDialog = reactive({ open: false, kind: 'copy', items: [], from: '', title: '', confirm: '' })

// Ask for a folder for something else than copying and moving; '' when closed.
let picked = null
export async function chooseFolder({ title, confirm, from = '' }) {
  if (!roots.value.length) await loadRoots()
  Object.assign(destDialog, { open: true, kind: 'choose', items: [], from, title, confirm })
  return new Promise((resolve) => { picked = resolve })
}

export function closeDest(dir = '') {
  destDialog.open = false
  picked?.(dir)
  picked = null
}

export async function openDest(kind, list) {
  if (kind === 'move' && await inUse(list)) return
  Object.assign(destDialog, { open: true, kind, items: list, from: list[0].parent })
}

export async function transfer(dest) {
  const { kind, items: list, from } = destDialog
  destDialog.open = false
  const what = list.length === 1 ? `"${list[0].name}"` : plural(list.length, 'item')
  try {
    const taken = dest === from ? null : await namesIn(dest)
    const answers = taken ? await askConflicts(list.map((i) => ({ ...i, taken: taken.get(i.name) }))) : list.map(() => 'keep')
    const chosen = list
      .map((i, n) => ({ path: i.path, conflict: answers[n] }))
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
  const paths = list.map((i) => i.path)
  const one = list.length === 1
  const what = one ? list[0].name : plural(list.length, 'item')
  let pending = 0
  const slow = setTimeout(() => { pending = toast.progress(`Checking ${what}…`, { name: what }) }, 400)
  try {
    const { summary, usedBy } = await summarize(paths)
    clearTimeout(slow)
    toast.dismiss(pending)
    if (usedBy.length) {
      showInUse(list, usedBy)
      return
    }
    if (!(await confirmDialog({
      title: one ? `Delete "${what}"?` : `Delete ${what}?`,
      message: deleteMessage(summary),
      confirmText: 'Delete',
      danger: true,
    }))) return
    pending = toast.progress(`Deleting ${what}…`, { name: what })
    await apiFetch('/api/files/delete', { method: 'POST', body: JSON.stringify({ paths }) })
    toast.success(`${what} deleted`, { replace: pending, name: what })
  } catch (e) {
    toast.error(`Could not delete ${what}: ${e.message}`, { replace: pending })
  } finally {
    clearTimeout(slow)
    deleting = false
    refresh()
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

// onUpload(folder) chooses files on the computer.
export function itemMenu(list, onUpload) {
  const into = acceptsNew(list)
  return [
    list.length === 1 && (list[0].dir || viewKind(list[0])) && { label: 'Open', icon: fileIcon(list[0]), action: () => openItem(list[0]) },
    list.length === 1 && mayBeText(list[0]) && { label: 'Open as Text', icon: 'logs', action: () => openText(list[0], true) },
    searching.value && list.length === 1 && { label: 'Show in Folder', icon: 'folder', action: () => openFolder(list[0].parent, list[0].path) },
    can.download(list) && { label: 'Download', icon: 'pull', action: () => download(list) },
    { sep: true },
    into && { label: 'New Folder…', icon: 'folder-plus', action: () => openNewFolder(list[0].path) },
    into && { label: 'Upload Here…', icon: 'upload', action: () => onUpload(list[0]) },
    { sep: true },
    ...moreItems(list),
    { sep: true },
    list.length === 1 && list[0].dir && !list[0].broken && favoriteItem(list[0].path),
    { sep: true },
    can.remove(list) && { label: 'Delete…', icon: 'trash', danger: true, action: () => deleteItems(list) },
  ]
}
