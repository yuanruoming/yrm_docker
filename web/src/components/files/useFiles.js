import { computed, reactive, ref, watch } from 'vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { deleteMessage, joinPath, parentPath, rootLabel, rootOf, sortItems } from '../../lib/files'
import { toast } from '../../lib/toast'
import { uploaded } from './uploads'

export const roots = ref([]) // [{ path, available }]
export const path = ref('')
export const items = ref([])
export const writable = ref(false)
export const space = ref(null) // { total, free }
export const loaded = ref(false)
export const listError = ref('')
export const selected = ref('')
export const sort = reactive({ key: 'name', desc: false })

export const sorted = computed(() => sortItems(items.value, sort.key, sort.desc))
export const activeRoot = computed(() => rootOf(path.value, roots.value.map((r) => r.path)))

export const selectedItem = computed(() => items.value.find((i) => i.name === selected.value) || null)
export const labelOf = (root) => rootLabel(root, roots.value.map((r) => r.path))

export function sortBy(key) {
  if (sort.key === key) sort.desc = !sort.desc
  else Object.assign(sort, { key, desc: key !== 'name' }) // newest / largest first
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

let request = 0

// The old list stays until the new one is here, so moving around never flashes.
export async function openFolder(dir, select = '') {
  const mine = ++request
  visit(dir)
  try {
    const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(dir)}`)
    if (mine !== request) return
    const moved = path.value !== dir
    path.value = dir
    items.value = data.items
    writable.value = data.writable
    space.value = data.total ? { total: data.total, free: data.free } : null
    listError.value = ''
    if (select || moved) selected.value = select
  } catch (e) {
    if (mine !== request) return
    path.value = dir
    items.value = []
    writable.value = false
    space.value = null
    listError.value = e.message
  } finally {
    if (mine === request) loaded.value = true
  }
}

export async function refresh(select) {
  if (path.value) return openFolder(path.value, select)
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

watch(uploaded, ({ dir }) => { if (dir === path.value) refresh() })

export const canDownload = (item) => !item.dir && !item.broken && !item.special

export function download(item) {
  const a = document.createElement('a')
  a.href = `/api/files/download?path=${encodeURIComponent(joinPath(path.value, item.name))}`
  a.download = item.name
  a.click()
}

export function openItem(item) {
  if (item.broken) return
  if (item.dir) openFolder(joinPath(path.value, item.name))
  else if (canDownload(item)) download(item)
}

// ---- New folder / rename (same dialog) ----
export const nameDialog = reactive({ open: false, item: null, dir: '', name: '', busy: false, error: '' })

export function openNewFolder() {
  Object.assign(nameDialog, { open: true, item: null, dir: path.value, name: '', busy: false, error: '' })
}

export function openRename(item) {
  Object.assign(nameDialog, { open: true, item, dir: path.value, name: item.name, busy: false, error: '' })
}

export async function submitName() {
  const d = nameDialog
  const name = d.name.trim()
  if (d.busy) return
  if (d.item && name === d.item.name) {
    d.open = false
    return
  }
  d.busy = true
  d.error = ''
  try {
    const [url, body] = d.item
      ? ['/api/files/rename', { path: joinPath(d.dir, d.item.name), name }]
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

// ---- Delete ----
let deleting = false

export async function deleteItem(item) {
  if (deleting) return
  deleting = true
  const dir = path.value
  const target = joinPath(dir, item.name)
  let pending = 0
  const slow = setTimeout(() => { pending = toast.progress(`Checking ${item.name}…`) }, 400)
  try {
    const { summary, usedBy } = await apiFetch(`/api/files/summary?path=${encodeURIComponent(target)}`)
    clearTimeout(slow)
    toast.dismiss(pending)
    if (!(await confirmDialog({
      title: `Delete "${item.name}"?`,
      message: deleteMessage(summary, usedBy),
      confirmText: 'Delete',
      danger: true,
    }))) return
    pending = toast.progress(`Deleting ${item.name}…`)
    await apiFetch('/api/files/delete', { method: 'POST', body: JSON.stringify({ path: target }) })
    toast.success(`${item.name} deleted`)
  } catch (e) {
    toast.error(`Could not delete ${item.name}: ${e.message}`)
  } finally {
    clearTimeout(slow)
    toast.dismiss(pending)
    deleting = false
    if (dir === path.value) refresh()
  }
}

export function itemMenu(item) {
  return [
    item.dir && { label: 'Open', icon: 'folder', action: () => openItem(item) },
    canDownload(item) && { label: 'Download', icon: 'pull', action: () => download(item) },
    { sep: true },
    !item.locked && { label: 'Rename…', icon: 'edit', action: () => openRename(item) },
    { sep: true },
    !item.locked && { label: 'Delete…', icon: 'trash', danger: true, action: () => deleteItem(item) },
  ]
}
