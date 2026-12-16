<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { openContextMenu } from '../../lib/menu'
import { fileIcon, fileSize, fileTime, isPhoto, pictureUrl, placeOf } from '../../lib/files'
import { favoriteItem } from './favorites'
import { search, searching } from './search'
import {
  activeRoot, can, collapse, cursor, deleteItems, expand, goUp, isExpanded, itemMenu, items, layout, listError, loaded, openItem,
  openNewFolder, openRename, path, refresh, reveal, rows, select, selectAll, selected, selection, selectTo, sort, sortBy,
  toggle, writable,
} from './useFiles'

const emit = defineEmits(['upload', 'upload-folder', 'drop-files'])

// Huge folders: rows are added while scrolling.
const PAGE = 200
const limit = ref(PAGE)
const bodyRef = ref(null)
const shown = computed(() => rows.value.slice(0, limit.value))

function onScroll(e) {
  const el = e.target
  if (limit.value < rows.value.length && el.scrollTop + el.clientHeight > el.scrollHeight - 600) limit.value += PAGE
}

const grid = computed(() => layout.value === 'grid')
const noThumb = ref(new Set()) // addresses of pictures that could not be read

watch([path, layout, () => search.text], () => {
  noThumb.value = new Set()
  limit.value = PAGE
  if (bodyRef.value) bodyRef.value.scrollTop = 0
})

watch(reveal, async ({ path: target }) => {
  const i = rows.value.findIndex((it) => it.path === target)
  if (i < 0) return
  if (i >= limit.value) limit.value = i + PAGE
  await nextTick()
  bodyRef.value?.querySelector('.cursor')?.scrollIntoView({ block: 'nearest' })
}, { flush: 'post' })

const current = () => rows.value.find((it) => it.path === cursor.value)

function go(item, extend) {
  if (!item) return
  if (extend) selectTo(item)
  else select(item)
  reveal.value = { path: item.path }
}

function move(by, extend) {
  const at = current()
  // Shift stays within one folder and skips what is expanded in between.
  const list = at && extend ? rows.value.filter((it) => it.parent === at.parent) : rows.value
  go(list[at ? Math.min(list.length - 1, Math.max(0, list.indexOf(at) + by)) : 0], at && extend)
}

function moveLine(dir, extend) {
  if (!grid.value) return move(dir, extend)
  const columns = getComputedStyle(bodyRef.value).gridTemplateColumns.split(' ').length
  if (dir < 0 && rows.value.indexOf(current()) < columns) return
  move(dir * columns, extend)
}

function right() {
  const at = current()
  if (!at?.dir || at.broken || searching.value) return
  if (!isExpanded(at.path)) expand(at)
  else if (rows.value[rows.value.indexOf(at) + 1]?.parent === at.path) move(1)
}

function left() {
  const at = current()
  if (!at || searching.value) return
  if (at.dir && isExpanded(at.path)) collapse(at)
  else go(rows.value.find((it) => it.path === at.parent))
}

function onKey(e) {
  if (e.altKey || e.target !== bodyRef.value) return
  const ctrl = e.ctrlKey || e.metaKey
  const list = selection.value
  const run = (ctrl ? { a: selectAll } : {
    ArrowDown: () => moveLine(1, e.shiftKey),
    ArrowUp: () => moveLine(-1, e.shiftKey),
    ArrowRight: () => (grid.value ? move(1, e.shiftKey) : right()),
    ArrowLeft: () => (grid.value ? move(-1, e.shiftKey) : left()),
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
  if (e.shiftKey) selectTo(item)
  else if (e.ctrlKey || e.metaKey) toggle(item)
  else select(item)
}

const flip = (item) => (isExpanded(item.path) ? collapse(item) : expand(item))

function rowContext(ev, item) {
  if (!selected.value.has(item.path)) select(item)
  const menu = itemMenu(selection.value, (folder) => emit('upload', folder))
  if (menu.some((i) => i && !i.sep)) openContextMenu(ev, menu)
  else ev.stopPropagation()
}

function blankContext(ev) {
  if (searching.value) return openContextMenu(ev, [{ label: 'Refresh', icon: 'restart', action: () => refresh() }])
  openContextMenu(ev, [
    writable.value && { label: 'New Folder…', icon: 'folder-plus', action: () => openNewFolder(path.value) },
    writable.value && { label: 'Upload…', icon: 'upload', action: () => emit('upload') },
    writable.value && { label: 'Upload Folder…', icon: 'upload', action: () => emit('upload-folder') },
    { sep: true },
    items.value.length > 0 && { label: 'Select All', icon: 'check', action: () => { select(); selectAll() } },
    path.value && path.value !== activeRoot.value && favoriteItem(path.value),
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
</script>

<template>
  <div class="fl" :class="{ searching: searching && !grid }" @dragenter="onDragEnter" @dragleave="onDragLeave" @dragover="onDragOver" @drop="onDrop">
    <div class="fl-head" :class="{ grid }">
      <span v-if="grid">Sort by</span>
      <template v-for="c in COLS" :key="c.key">
        <button :class="[c.key, { on: sort.key === c.key }]" @click="sortBy(c.key)">{{ c.label }}</button>
        <span v-if="searching && !grid && c.key === 'name'">Folder</span>
      </template>
    </div>
    <div ref="bodyRef" class="fl-body" :class="{ grid }" tabindex="0" @scroll="onScroll" @keydown="onKey" @contextmenu="blankContext" @click.self="select()">
      <div
        v-for="it in shown"
        :key="it.path"
        :class="[grid ? 'fl-tile' : 'fl-row', { on: selected.has(it.path), cursor: cursor === it.path, dim: it.name.startsWith('.') || it.broken }]"
        @click="onRowClick($event, it)"
        @dblclick="openItem(it)"
        @contextmenu="rowContext($event, it)"
      >
        <template v-if="grid">
          <span class="fl-thumb">
            <img
              v-if="isPhoto(it) && !noThumb.has(pictureUrl('thumb', it))"
              :src="pictureUrl('thumb', it)"
              alt=""
              loading="lazy"
              decoding="async"
              draggable="false"
              @error="noThumb.add(pictureUrl('thumb', it))"
            />
            <Icon v-else :name="fileIcon(it)" :size="it.dir ? 46 : 38" :stroke="1.3" :class="{ dir: it.dir }" />
          </span>
          <span class="fl-label">{{ it.name }}</span>
        </template>
        <template v-else>
          <span class="fl-name" :style="{ paddingLeft: `${it.depth * 22}px` }">
            <button v-if="it.dir && !it.broken && !searching" class="fl-arrow" :class="{ open: isExpanded(it.path) }" tabindex="-1" @mousedown.prevent @click.stop="flip(it)" @dblclick.stop><Icon name="chevron" :size="14" /></button>
            <i v-else-if="!searching" class="fl-arrow"></i>
            <Icon :name="fileIcon(it)" :size="17" :stroke="1.7" :class="{ dir: it.dir }" /><span>{{ it.name }}</span>
          </span>
          <span v-if="searching" class="fl-dim fl-place">{{ placeOf(it.parent, path) }}</span>
          <span class="fl-dim">{{ fileTime(it.modified) }}</span>
          <span class="fl-dim fl-size">{{ it.dir || it.broken ? '—' : fileSize(it.size) }}</span>
        </template>
      </div>
      <template v-if="searching">
        <div v-if="search.error" class="fl-empty">{{ search.error }}</div>
        <div v-else-if="!rows.length && !search.running" class="fl-empty">Nothing found.</div>
      </template>
      <div v-else-if="listError" class="fl-empty">{{ listError }}</div>
      <div v-else-if="loaded && !rows.length" class="fl-empty">This folder is empty.</div>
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
  grid-template-columns: minmax(0, 1fr) 130px 84px;
  align-items: center;
  gap: 14px;
  padding: 0 14px 0 8px;
}
.searching .fl-head, .searching .fl-row { grid-template-columns: minmax(0, 3fr) minmax(0, 2fr) 130px 84px; padding-left: 14px; }
.searching .fl-head button.name { padding-left: 0; }
.fl-head span { font-size: 12px; color: var(--c-text-3); }
.fl-place { overflow: hidden; text-overflow: ellipsis; }
/* Same scrollbar gutter as the list, so the columns line up. */
.fl-head { flex: none; height: 34px; border-bottom: 1px solid var(--c-border); overflow: hidden; scrollbar-gutter: stable; }
.fl-head button { border: none; background: none; padding: 0; text-align: left; color: var(--c-text-3); font-size: 12px; cursor: pointer; }
.fl-head button:hover { color: var(--c-text-2); }
.fl-head button.on { color: var(--c-accent-text); }
.fl-head button.size { text-align: right; }
.fl-head button.name { padding-left: 24px; }
/* No columns in the grid: the same buttons, side by side. */
.fl-head.grid { display: flex; gap: 16px; padding-left: 16px; font-size: 12px; color: var(--c-text-3); }
.fl-head.grid button.name { padding-left: 0; }
.fl-arrow { flex: none; display: grid; place-items: center; width: 20px; height: 24px; margin-right: -6px; padding: 0; border: none; border-radius: 6px; background: none; color: var(--c-text-3); }
button.fl-arrow { cursor: pointer; }
button.fl-arrow:hover { background: var(--c-hover); color: var(--c-text); }
.fl-arrow .ico { transform: rotate(-90deg); transition: transform 0.12s ease; }
.fl-arrow.open .ico { transform: none; }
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
.fl-body.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(136px, 1fr));
  align-content: start;
  gap: 6px;
  padding: 10px 4px 24px 10px;
}
.fl-tile { min-width: 0; padding: 6px 6px 8px; border-radius: var(--r-md); cursor: default; }
.fl-tile:hover { background: var(--c-hover); }
.fl-tile.on { background: var(--c-accent-soft); }
.fl-tile.dim { opacity: 0.55; }
.fl-thumb { display: grid; place-items: center; height: 112px; border-radius: 8px; overflow: hidden; color: var(--c-text-3); }
.fl-thumb img { width: 100%; height: 100%; object-fit: cover; background: var(--c-surface); }
.fl-thumb .dir { color: #7dd3fc; }
.fl-label { display: block; margin-top: 7px; font-size: var(--fs-sm); text-align: center; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.grid .fl-empty { grid-column: 1 / -1; }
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
