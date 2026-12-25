<script setup>
// Folder chooser for "Copy to…", "Move to…" and chooseFolder().
import { computed, nextTick, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { breadcrumbs, isWithin, joinPath, plural, rootOf, sortItems } from '../../lib/files'
import { closeDest, destDialog, labelOf, roots, transfer } from './useFiles'

const dir = ref('') // '' = list of locations
const folders = ref([])
const writable = ref(false)
const error = ref('')
let request = 0

const rootPaths = computed(() => roots.value.map((r) => r.path))
const crumbs = computed(() => {
  const root = rootOf(dir.value, rootPaths.value)
  return root ? breadcrumbs(dir.value, root, labelOf(root)) : []
})
const move = computed(() => destDialog.kind === 'move')
const choosing = computed(() => destDialog.kind === 'choose')
const title = computed(() => {
  if (choosing.value) return destDialog.title
  const list = destDialog.items
  return `${move.value ? 'Move' : 'Copy'} ${list.length === 1 ? `"${list[0].name}"` : plural(list.length, 'item')} to…`
})
// Folders that are being copied or moved cannot be their own destination.
const own = computed(() => destDialog.items.filter((i) => i.dir).map((i) => i.path))
const hint = computed(() => {
  if (!dir.value || error.value) return ''
  if (move.value && dir.value === destDialog.from) return 'Already in this folder'
  return writable.value ? '' : 'Read-only'
})
const ready = computed(() => !!dir.value && writable.value && !error.value && !(move.value && dir.value === destDialog.from))

async function open(path) {
  const mine = ++request
  adding.value = false
  error.value = ''
  if (!path) {
    dir.value = ''
    writable.value = false
    folders.value = roots.value.filter((r) => r.available).map((r) => ({ name: labelOf(r.path), path: r.path }))
    return
  }
  try {
    const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(path)}`)
    if (mine !== request) return
    folders.value = sortItems(data.items.filter((i) => i.dir), 'name').map((i) => ({ name: i.name, path: joinPath(path, i.name) }))
    writable.value = data.writable
  } catch (e) {
    if (mine !== request) return
    folders.value = []
    writable.value = false
    error.value = e.message
  }
  dir.value = path
}

// ---- New folder ----
const adding = ref(false)
const newName = ref('')
const inputRef = ref(null)

async function startAdding() {
  newName.value = ''
  error.value = ''
  adding.value = true
  await nextTick()
  inputRef.value?.focus()
}

async function add() {
  const name = newName.value.trim()
  if (!name) return
  try {
    await apiFetch('/api/files/mkdir', { method: 'POST', body: JSON.stringify({ dir: dir.value, name }) })
    await open(joinPath(dir.value, name))
  } catch (e) {
    error.value = e.message
  }
}

watch(() => destDialog.open, (on) => { if (on) open(destDialog.kind === 'move' ? '' : destDialog.from) })
</script>

<template>
  <BaseModal :open="destDialog.open" :title="title" :width="480" :error="error" @close="closeDest()">
    <div class="dd-path">
      <button :class="{ cur: !dir }" @click="open('')">Files</button>
      <template v-for="(c, i) in crumbs" :key="c.path">
        <Icon name="chevron" :size="12" class="dd-sep" />
        <button :class="{ cur: i === crumbs.length - 1 }" @click="open(c.path)">{{ c.name }}</button>
      </template>
      <span class="dd-hint">{{ hint }}</span>
    </div>
    <div class="dd-list">
      <form v-if="adding" class="dd-new" @submit.prevent="add">
        <Icon name="folder-plus" :size="16" :stroke="1.7" />
        <input ref="inputRef" v-model="newName" class="text-in" placeholder="Folder name" autocomplete="off" spellcheck="false" @keydown.esc.stop="adding = false" />
        <button class="btn small" :disabled="!newName.trim()">Create</button>
      </form>
      <button v-for="f in folders" :key="f.path" class="dd-row" :disabled="own.some((o) => isWithin(f.path, o))" @click="open(f.path)">
        <Icon :name="dir ? 'folder' : 'disk'" :size="16" :stroke="1.7" /><span>{{ f.name }}</span>
      </button>
      <p v-if="!folders.length && !error && !adding" class="dd-empty">No folders in here.</p>
    </div>
    <template #footer>
      <button class="btn dd-add" :disabled="!writable || adding" @click="startAdding"><Icon name="folder-plus" :size="13" /><span>New Folder</span></button>
      <button class="btn" @click="closeDest()">Cancel</button>
      <button class="btn primary" :disabled="!ready" @click="choosing ? closeDest(dir) : transfer(dir)">{{ choosing ? destDialog.confirm : move ? 'Move Here' : 'Copy Here' }}</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.dd-path { display: flex; flex-wrap: wrap; align-items: center; min-height: 24px; margin-left: -5px; }
.dd-path button {
  max-width: 180px;
  padding: 2px 5px;
  border: none;
  border-radius: 6px;
  background: none;
  color: var(--c-text-2);
  font: inherit;
  font-size: var(--fs-md);
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dd-path button:hover { background: var(--c-hover); }
.dd-path button.cur { color: var(--c-text); font-weight: 500; }
.dd-sep { transform: rotate(-90deg); color: var(--c-text-3); }
.dd-list {
  height: 260px;
  overflow-y: auto;
  padding: 5px;
  border: 1px solid var(--c-border);
  border-radius: var(--r-md);
  background: var(--c-surface);
}
.dd-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: none;
  border-radius: 8px;
  background: none;
  color: var(--c-text);
  font-size: var(--fs-md);
  text-align: left;
  cursor: pointer;
}
.dd-row:hover:not(:disabled) { background: var(--c-hover); }
.dd-row:disabled { opacity: 0.4; cursor: default; }
.dd-row .ico { color: #7dd3fc; }
.dd-row span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dd-empty { padding: 100px 0; text-align: center; font-size: var(--fs-sm); color: var(--c-text-3); }
.dd-hint { margin-left: auto; font-size: var(--fs-sm); color: var(--c-text-3); }
.dd-new { display: flex; align-items: center; gap: 10px; padding: 3px 4px 3px 10px; }
.dd-new .ico { color: #7dd3fc; }
.dd-new .text-in { flex: 1; min-width: 0; padding: 5px 8px; }
.dd-add { margin-right: auto; }
.phone .dd-row { min-height: 46px; font-size: 15px; }
.phone .dd-path button { padding: 7px 5px; font-size: 14.5px; }
.phone .dd-add { flex: 1 0 100%; }
</style>
