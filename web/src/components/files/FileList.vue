<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { openContextMenu } from '../../lib/menu'
import { fileIcon, fileSize, fileTime } from '../../lib/files'
import {
  can, cursor, deleteItems, goUp, itemMenu, items, listError, loaded, openItem, openNewFolder, openRename, path,
  refresh, reveal, select, selected, selection, selectTo, sort, sortBy, sorted, toggle, toggleAll, writable,
} from './useFiles'

const emit = defineEmits(['upload', 'upload-folder', 'drop-files'])

// Huge folders: rows are added while scrolling.
const PAGE = 200
const limit = ref(PAGE)
const bodyRef = ref(null)
const rows = computed(() => sorted.value.slice(0, limit.value))

function onScroll(e) {
  const el = e.target
  if (limit.value < sorted.value.length && el.scrollTop + el.clientHeight > el.scrollHeight - 600) limit.value += PAGE
}

watch(path, () => {
  limit.value = PAGE
  if (bodyRef.value) bodyRef.value.scrollTop = 0
})

watch(reveal, async ({ name }) => {
  const i = sorted.value.findIndex((it) => it.name === name)
  if (i < 0) return
  if (i >= limit.value) limit.value = i + PAGE
  await nextTick()
  bodyRef.value?.querySelector('.fl-row.cursor')?.scrollIntoView({ block: 'nearest' })
}, { flush: 'post' })

function move(by, extend) {
  const list = sorted.value
  if (!list.length) return
  const i = list.findIndex((it) => it.name === cursor.value)
  const name = list[i < 0 ? 0 : Math.min(list.length - 1, Math.max(0, i + by))].name
  if (extend && i >= 0) selectTo(name)
  else select(name)
  reveal.value = { name }
}

function onKey(e) {
  if (e.altKey || e.target !== bodyRef.value) return
  const ctrl = e.ctrlKey || e.metaKey
  const list = selection.value
  const run = (ctrl ? { a: () => { if (selected.value.size < items.value.length) toggleAll() } } : {
    ArrowDown: () => move(1, e.shiftKey),
    ArrowUp: () => move(-1, e.shiftKey),
    Backspace: goUp,
    Enter: () => list.length === 1 && openItem(list[0]),
    F2: () => can.rename(list) && openRename(list[0]),
    Delete: () => deleteItems(list),
  })[e.key]
  if (!run) return
  e.preventDefault()
  run()
}

function onRowClick(e, item) {
  if (e.shiftKey) selectTo(item.name)
  else if (e.ctrlKey || e.metaKey) toggle(item.name)
  else select(item.name)
}

function onCheck(e, item) {
  if (e.shiftKey) selectTo(item.name)
  else toggle(item.name)
}

function rowContext(ev, item) {
  if (!selected.value.has(item.name)) select(item.name)
  const menu = itemMenu(selection.value)
  if (menu.some((i) => i && !i.sep)) openContextMenu(ev, menu)
  else ev.stopPropagation()
}

function blankContext(ev) {
  openContextMenu(ev, [
    writable.value && { label: 'New Folder…', icon: 'folder-plus', action: openNewFolder },
    writable.value && { label: 'Upload…', icon: 'upload', action: () => emit('upload') },
    writable.value && { label: 'Upload Folder…', icon: 'upload', action: () => emit('upload-folder') },
    { sep: true },
    { label: 'Refresh', icon: 'restart', action: () => refresh() },
  ])
}

// ---- Files dragged in from the computer ----
const dragging = ref(0) // enter / leave also fire for every child element
const hasFiles = (e) => e.dataTransfer?.types.includes('Files')

function onDragEnter(e) {
  if (hasFiles(e)) dragging.value++
}
function onDragLeave(e) {
  if (hasFiles(e)) dragging.value = Math.max(0, dragging.value - 1)
}
function onDragOver(e) {
  if (!hasFiles(e)) return
  e.preventDefault()
  e.dataTransfer.dropEffect = writable.value ? 'copy' : 'none'
}
function onDrop(e) {
  dragging.value = 0
  if (!hasFiles(e)) return
  e.preventDefault()
  if (writable.value) emit('drop-files', e.dataTransfer)
}

const COLS = [{ key: 'name', label: 'Name' }, { key: 'modified', label: 'Modified' }, { key: 'size', label: 'Size' }]
const allOn = computed(() => items.value.length > 0 && selected.value.size === items.value.length)
</script>

<template>
  <div class="fl" :class="{ picking: selected.size }" @dragenter="onDragEnter" @dragleave="onDragLeave" @dragover="onDragOver" @drop="onDrop">
    <div class="fl-head">
      <button class="fl-check" :class="{ on: allOn }" :disabled="!items.length" @click="toggleAll"><Icon name="check" :size="10" :stroke="3.5" /></button>
      <button v-for="c in COLS" :key="c.key" :class="[c.key, { on: sort.key === c.key }]" @click="sortBy(c.key)">{{ c.label }}</button>
    </div>
    <div ref="bodyRef" class="fl-body" tabindex="0" @scroll="onScroll" @keydown="onKey" @contextmenu="blankContext" @click.self="select()">
      <div
        v-for="it in rows"
        :key="it.name"
        class="fl-row"
        :class="{ on: selected.has(it.name), cursor: cursor === it.name, dim: it.name.startsWith('.') || it.broken }"
        @click="onRowClick($event, it)"
        @dblclick="openItem(it)"
        @contextmenu="rowContext($event, it)"
      >
        <button class="fl-check" tabindex="-1" :class="{ on: selected.has(it.name) }" @click.stop="onCheck($event, it)" @dblclick.stop><Icon name="check" :size="10" :stroke="3.5" /></button>
        <span class="fl-name"><Icon :name="fileIcon(it)" :size="17" :stroke="1.7" :class="{ dir: it.dir }" /><span>{{ it.name }}</span></span>
        <span class="fl-dim">{{ fileTime(it.modified) }}</span>
        <span class="fl-dim fl-size">{{ it.dir || it.broken ? '—' : fileSize(it.size) }}</span>
      </div>
      <div v-if="listError" class="fl-empty">{{ listError }}</div>
      <div v-else-if="loaded && !sorted.length" class="fl-empty">This folder is empty.</div>
    </div>
    <div v-if="dragging && writable" class="fl-drop"><Icon name="upload" :size="26" :stroke="1.6" /><span>Drop to upload here</span></div>
  </div>
</template>

<style scoped>
.fl {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--c-border);
  border-radius: var(--r-lg);
  background: var(--c-surface);
  overflow: hidden;
}
.fl-head, .fl-row {
  display: grid;
  grid-template-columns: 16px minmax(0, 1fr) 130px 84px;
  align-items: center;
  gap: 14px;
  padding: 0 14px;
}
/* Same scrollbar gutter as the list, so the columns line up. */
.fl-head { flex: none; height: 34px; border-bottom: 1px solid var(--c-border); overflow: hidden; scrollbar-gutter: stable; }
.fl-head button:not(.fl-check) { border: none; background: none; padding: 0; text-align: left; color: var(--c-text-3); font-size: 12px; cursor: pointer; }
.fl-head button:not(.fl-check):hover { color: var(--c-text-2); }
.fl-head button.on:not(.fl-check) { color: var(--c-accent-text); }
.fl-head button.size:not(.fl-check) { text-align: right; }
.fl-check {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  padding: 0;
  border: 1.5px solid rgba(255, 255, 255, 0.3);
  border-radius: 5px;
  background: none;
  color: transparent;
  cursor: pointer;
  opacity: 0;
}
.picking .fl-check, .fl-row:hover .fl-check, .fl-head:hover .fl-check:enabled { opacity: 1; }
.fl-check.on { background: var(--c-accent); border-color: var(--c-accent); color: #fff; }
.fl-body { flex: 1; min-height: 0; overflow-y: auto; scrollbar-gutter: stable; outline: none; padding-bottom: 24px; }
.fl-row { height: 38px; font-size: var(--fs-md); cursor: default; }
.fl-row:hover { background: var(--c-hover); }
.fl-row.on { background: var(--c-accent-soft); }
.fl-row.dim .fl-name { opacity: 0.55; }
.fl-name { display: flex; align-items: center; gap: 10px; min-width: 0; }
.fl-name span { overflow: hidden; text-overflow: ellipsis; white-space: pre; }
.fl-name .ico { color: var(--c-text-3); }
.fl-name .ico.dir { color: #7dd3fc; }
.fl-dim { font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; white-space: nowrap; }
.fl-size { text-align: right; }
.fl-empty { padding: 60px 20px; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
.fl-drop {
  position: absolute;
  inset: 6px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  border: 2px dashed var(--c-accent-border);
  border-radius: 12px;
  background: rgba(20, 32, 58, 0.9);
  color: var(--c-accent-text);
  font-size: var(--fs-md);
  pointer-events: none;
}
</style>
