<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import { openContextMenu } from '../../lib/menu'
import { fileIcon, fileSize, fileTime } from '../../lib/files'
import {
  deleteItem, goUp, itemMenu, loaded, listError, openItem, openNewFolder, openRename,
  path, refresh, selected, sort, sortBy, sorted, writable,
} from './useFiles'

const emit = defineEmits(['upload'])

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

watch(selected, async (name) => {
  const i = sorted.value.findIndex((it) => it.name === name)
  if (i < 0) return
  if (i >= limit.value) limit.value = i + PAGE
  await nextTick()
  bodyRef.value?.querySelector('.fl-row.on')?.scrollIntoView({ block: 'nearest' })
}, { flush: 'post' })

function move(step) {
  const list = sorted.value
  if (!list.length) return
  const i = list.findIndex((it) => it.name === selected.value)
  selected.value = list[i < 0 ? 0 : Math.min(list.length - 1, Math.max(0, i + step))].name
}

function onKey(e) {
  if (e.ctrlKey || e.metaKey || e.altKey || e.target !== bodyRef.value) return
  const item = sorted.value.find((it) => it.name === selected.value)
  const run = {
    ArrowDown: () => move(1),
    ArrowUp: () => move(-1),
    Backspace: goUp,
    Enter: () => item && openItem(item),
    F2: () => item && !item.locked && openRename(item),
    Delete: () => item && !item.locked && deleteItem(item),
  }[e.key]
  if (!run) return
  e.preventDefault()
  run()
}

const hasMenu = (item) => item.dir || !item.locked || (!item.broken && !item.special)

function rowContext(ev, item) {
  selected.value = item.name
  if (hasMenu(item)) openContextMenu(ev, itemMenu(item))
  else ev.stopPropagation()
}

function blankContext(ev) {
  openContextMenu(ev, [
    writable.value && { label: 'New Folder…', icon: 'folder', action: openNewFolder },
    writable.value && { label: 'Upload…', icon: 'upload', action: () => emit('upload') },
    { sep: true },
    { label: 'Refresh', icon: 'restart', action: () => refresh() },
  ])
}

const COLS = [{ key: 'name', label: 'Name' }, { key: 'modified', label: 'Modified' }, { key: 'size', label: 'Size' }]
</script>

<template>
  <div class="fl">
    <div class="fl-head">
      <button v-for="c in COLS" :key="c.key" :class="[c.key, { on: sort.key === c.key }]" @click="sortBy(c.key)">{{ c.label }}</button>
    </div>
    <div ref="bodyRef" class="fl-body" tabindex="0" @scroll="onScroll" @keydown="onKey" @contextmenu="blankContext" @click.self="selected = ''">
      <div
        v-for="it in rows"
        :key="it.name"
        class="fl-row"
        :class="{ on: selected === it.name, dim: it.name.startsWith('.') || it.broken }"
        @click="selected = it.name"
        @dblclick="openItem(it)"
        @contextmenu="rowContext($event, it)"
      >
        <span class="fl-name"><Icon :name="fileIcon(it)" :size="17" :stroke="1.7" :class="{ dir: it.dir }" /><span>{{ it.name }}</span></span>
        <span class="fl-dim">{{ fileTime(it.modified) }}</span>
        <span class="fl-dim fl-size">{{ it.dir || it.broken ? '—' : fileSize(it.size) }}</span>
        <span @dblclick.stop><ActionMenu v-if="hasMenu(it)" :items="itemMenu(it)" /></span>
      </div>
      <div v-if="listError" class="fl-empty">{{ listError }}</div>
      <div v-else-if="loaded && !sorted.length" class="fl-empty">This folder is empty.</div>
    </div>
  </div>
</template>

<style scoped>
.fl {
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
  grid-template-columns: minmax(0, 1fr) 130px 84px 34px;
  align-items: center;
  gap: 14px;
  padding: 0 10px 0 14px;
}
/* Same scrollbar gutter as the list, so the columns line up. */
.fl-head { flex: none; height: 34px; border-bottom: 1px solid var(--c-border); overflow: hidden; scrollbar-gutter: stable; }
.fl-head button { border: none; background: none; text-align: left; color: var(--c-text-3); font-size: 12px; cursor: pointer; }
.fl-head button:hover { color: var(--c-text-2); }
.fl-head button.on { color: var(--c-accent-text); }
.fl-head button.size { text-align: right; }
.fl-body { flex: 1; min-height: 0; overflow-y: auto; scrollbar-gutter: stable; outline: none; padding-bottom: 24px; }
.fl-row { height: 38px; font-size: var(--fs-md); cursor: default; }
.fl-row:hover { background: var(--c-hover); }
.fl-row.on { background: var(--c-accent-soft); }
.fl-row.dim .fl-name { opacity: 0.55; }
.fl-name { display: flex; align-items: center; gap: 10px; min-width: 0; }
.fl-name span { overflow: hidden; text-overflow: ellipsis; white-space: pre; }
.fl-name .ico { color: var(--c-text-3); }
.fl-name .ico.dir { color: #fbbf24; }
.fl-dim { font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; white-space: nowrap; }
.fl-size { text-align: right; }
.fl-empty { padding: 60px 20px; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
</style>
