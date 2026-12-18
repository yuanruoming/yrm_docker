<script setup>
// Files on the phone: locations first, then one folder at a time. A tap opens, a long press selects.
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneScreen from './PhoneScreen.vue'
import { useEscape } from '../../lib/escape'
import { favoriteLabels, fileIcon, fileSize, fileTime, isPhoto, parentPath, pictureUrl, placeOf, plural } from '../../lib/files'
import { openContextMenu, openMenuForAnchor } from '../../lib/menu'
import { favoriteItem, favorites } from '../files/favorites'
import { found, search, searching } from '../files/search'
import { addUploads } from '../files/uploads'
import {
  activeRoot, can, deleteItems, download, forgetVisited, itemMenu, labelOf, layout, leaveSearch, listError, loaded, loadRoots,
  moreItems, openDest, openFolder, openItem, openNewFolder, path, refresh, reveal, roots, rows, searchFor, select, selectAll,
  selected, selection, setLayout, sort, sortBy, toggle, writable,
} from '../files/useFiles'

const props = defineProps({ active: Boolean })
const emit = defineEmits(['home'])

// ---- Moving around ----
// Back goes to the folder before, whichever way this one was reached.
const atTop = ref(!path.value) // the list of locations
let trail = []
let goingBack = false
watch(path, (next, old) => {
  if (!goingBack && !atTop.value && old) trail.push(old)
}, { flush: 'sync' })

async function enter(dir) {
  await openFolder(dir)
  trail = []
  atTop.value = false
}

function reset() {
  stopPicking()
  leaveSearch()
  forgetVisited()
  trail = []
  atTop.value = true
}
defineExpose({ reset })

async function back() {
  if (picking.value) return stopPicking()
  if (searchOpen.value) return closeSearch()
  if (atTop.value) return emit('home')
  const to = trail.pop()
  if (!to) return reset()
  goingBack = true
  await openFolder(to, parentPath(path.value) === to ? path.value : '')
  goingBack = false
}
useEscape(() => props.active, back, { page: true })

const places = computed(() => roots.value.map((r) => ({ ...r, label: labelOf(r.path) })))
const title = computed(() => (path.value === activeRoot.value ? labelOf(path.value) : path.value.slice(path.value.lastIndexOf('/') + 1)))

// ---- Selecting ----
const picking = ref(false)
function pick(item) {
  picking.value = true
  select(item)
}
function stopPicking() {
  if (!picking.value) return
  picking.value = false
  select()
}
// Deleted, moved or tapped away.
watch(() => selection.value.length, (n) => { if (!n) picking.value = false })

function onHold(ev, item) {
  ev.preventDefault()
  if (!picking.value) pick(item)
}
const onTap = (item) => (picking.value ? toggle(item) : openItem(item))

function pickAll() {
  selectAll()
  picking.value = selection.value.length > 0
}

const barItems = computed(() => {
  const list = selection.value
  return [
    { label: 'Download', icon: 'pull', off: !can.download(list), run: () => { download(list); stopPicking() } },
    { label: 'Copy', icon: 'copy', off: !can.copy(list), run: () => openDest('copy', list) },
    { label: 'Move', icon: 'move', off: !can.copy(list) || !can.remove(list), run: () => openDest('move', list) },
    { label: 'Delete', icon: 'trash', off: !can.remove(list), run: () => deleteItems(list), red: true },
    { label: 'More', icon: 'more', off: !more.value.length, run: (ev) => openMenuForAnchor(ev.currentTarget, more.value) },
  ]
})
// Copy and Move have their own buttons.
const more = computed(() => moreItems(selection.value).filter((i) => i && !i.sep && !/^(Copy|Move) to/.test(i.label)))

// ---- Search ----
const searchOpen = ref(false)
const searchRef = ref(null)
async function openSearch() {
  searchOpen.value = true
  await nextTick()
  searchRef.value?.focus()
}
function closeSearch() {
  searchOpen.value = false
  leaveSearch()
}
// Opening a folder from the results, or showing one of them in its folder, ends the search.
watch([path, reveal], ([dir, { path: target }], [from]) => {
  if (dir !== from || (target && !searching.value)) searchOpen.value = false
})
const foundText = computed(() => {
  if (search.running) return found.value.length ? `Searching… ${found.value.length} found` : 'Searching…'
  return search.more ? `First ${found.value.length} results` : plural(found.value.length, 'result')
})

// ---- Upload ----
const fileInput = ref(null)
const mediaInput = ref(null)
let uploadTo = ''
function chooseFiles(input, dir = path.value) {
  uploadTo = dir
  input.click()
}
function onPicked(ev) {
  const files = [...ev.target.files]
  ev.target.value = '' // the same file can be chosen again
  if (files.length) addUploads(uploadTo, files)
}

// ---- Menus ----
const addItems = () => [
  { label: 'Upload Files', icon: 'upload', action: () => chooseFiles(fileInput.value) },
  { label: 'Upload Photos & Videos', icon: 'image', action: () => chooseFiles(mediaInput.value) },
  { label: 'New Folder', icon: 'folder-plus', action: () => openNewFolder(path.value) },
]
const SORTS = [{ key: 'name', label: 'Name' }, { key: 'modified', label: 'Modified' }, { key: 'size', label: 'Size' }]
const ORDER = { name: ['A to Z', 'Z to A'], modified: ['Oldest first', 'Newest first'], size: ['Smallest first', 'Largest first'] }
const folderItems = () => [
  { heading: 'Sort by' },
  ...SORTS.map(({ key, label }) => ({ label, meta: sort.key === key ? ORDER[key][Number(sort.desc)] : '', checked: sort.key === key, action: () => sortBy(key) })),
  { sep: true },
  layout.value === 'grid'
    ? { label: 'Show as List', icon: 'list', action: () => setLayout('list') }
    : { label: 'Show as Grid', icon: 'apps', action: () => setLayout('grid') },
  rows.value.length > 0 && { label: 'Select All', icon: 'check', action: pickAll },
  !searching.value && path.value !== activeRoot.value && favoriteItem(path.value),
  { label: 'Refresh', icon: 'restart', action: () => refresh() },
]
const rowItems = (item) => [
  { label: 'Select', icon: 'check', action: () => pick(item) },
  ...itemMenu([item], (folder) => chooseFiles(fileInput.value, folder.path)),
]

// ---- List ----
const PAGE = 150 // rows are added while scrolling
const limit = ref(PAGE)
const bodyRef = ref(null)
const shown = computed(() => rows.value.slice(0, limit.value))
const noThumb = ref(new Set()) // addresses of pictures that could not be read
const scroller = () => bodyRef.value?.parentElement

function onScroll(e) {
  const el = e.target
  if (limit.value < rows.value.length && el.scrollTop + el.clientHeight > el.scrollHeight - 800) limit.value += PAGE
}
watch([path, layout, () => search.text], () => {
  noThumb.value = new Set()
  limit.value = PAGE
  if (scroller()) scroller().scrollTop = 0
})
watch(reveal, async ({ path: target }) => {
  const i = target ? rows.value.findIndex((it) => it.path === target) : -1
  if (i < 0) return
  if (i >= limit.value) limit.value = i + PAGE
  await nextTick()
  bodyRef.value?.querySelectorAll('.pf-item')[i]?.scrollIntoView({ block: 'center' })
}, { flush: 'post' })

const details = (it) => [
  searching.value && placeOf(it.parent, path.value),
  fileTime(it.modified),
  !it.dir && !it.broken && fileSize(it.size),
].filter(Boolean).join(' · ')
const thumb = (it) => isPhoto(it) && !noThumb.value.has(pictureUrl('thumb', it)) && pictureUrl('thumb', it)

watch(() => props.active, (on) => {
  if (!on) {
    closeSearch()
    stopPicking()
  } else if (atTop.value) loadRoots()
  else refresh()
}, { immediate: true })
</script>

<template>
  <div>
    <PhoneScreen v-if="atTop" title="Files">
      <div v-if="listError && !roots.length" class="pu-empty">{{ listError }}<button class="pu-wide" @click="loadRoots()">Try Again</button></div>
      <template v-else>
        <div class="pu-group"><span>Locations</span></div>
        <div class="pu-list">
          <PhoneRow v-for="r in places" :key="r.path" icon="disk" :title="r.label" :sub="r.available ? r.path : 'Not available'" :bad="!r.available" go @click="enter(r.path)" />
        </div>
        <template v-if="favorites.length">
          <div class="pu-group"><span>Favorites</span></div>
          <div class="pu-list">
            <PhoneRow v-for="f in favoriteLabels(favorites)" :key="f.path" icon="star" :title="f.label" :sub="f.path" go @click="enter(f.path)" @contextmenu="openContextMenu($event, [favoriteItem(f.path)])" />
          </div>
        </template>
      </template>
    </PhoneScreen>

    <PhoneScreen v-else :title="picking ? `${selection.length} selected` : title" back @back="back" @scroll.capture="onScroll">
      <template #actions>
        <button v-if="picking" class="ps-btn" aria-label="Select All" @click="pickAll"><Icon name="check" :size="21" /></button>
        <template v-else>
          <button class="ps-btn" aria-label="Search" @click="searchOpen ? closeSearch() : openSearch()"><Icon :name="searchOpen ? 'x' : 'search'" :size="20" /></button>
          <button class="ps-btn" aria-label="Folder menu" @click="openMenuForAnchor($event.currentTarget, folderItems())"><Icon name="more" :size="20" /></button>
          <button class="ps-btn" aria-label="Add" :disabled="!writable" @click="openMenuForAnchor($event.currentTarget, addItems())"><Icon name="plus" :size="23" /></button>
        </template>
      </template>
      <template #top>
        <input
          v-if="searchOpen"
          ref="searchRef"
          class="text-in ps-search"
          :value="search.text"
          enterkeyhint="search"
          placeholder="Search this folder"
          spellcheck="false"
          autocomplete="off"
          @input="searchFor($event.target.value)"
          @keydown.enter="searchRef.blur()"
        />
      </template>

      <div ref="bodyRef" class="pf" :class="{ grid: layout === 'grid' }">
        <div v-if="searching" class="pu-group pf-found"><span>{{ search.error || foundText }}</span></div>
        <template v-if="layout === 'grid'">
          <button v-for="it in shown" :key="it.path" class="pf-item pf-tile" :class="{ on: picking && selected.has(it.path), dim: it.name.startsWith('.') || it.broken }" @click="onTap(it)" @contextmenu="onHold($event, it)">
            <span class="pf-pic">
              <img v-if="thumb(it)" :src="thumb(it)" alt="" loading="lazy" decoding="async" draggable="false" @error="noThumb.add(pictureUrl('thumb', it))" />
              <Icon v-else :name="fileIcon(it)" :size="34" :stroke="1.4" :class="{ dir: it.dir }" />
              <i v-if="picking && selected.has(it.path)" class="pf-check"><Icon name="check" :size="13" /></i>
            </span>
            <span class="pf-label">{{ it.name }}</span>
          </button>
        </template>
        <div v-else-if="shown.length" class="pu-list">
          <div v-for="it in shown" :key="it.path" class="pf-item pf-row" :class="{ on: picking && selected.has(it.path), dim: it.name.startsWith('.') || it.broken }" @click="onTap(it)" @contextmenu="onHold($event, it)">
            <span class="pf-icon">
              <i v-if="picking" class="pf-check" :class="{ off: !selected.has(it.path) }"><Icon name="check" :size="13" /></i>
              <img v-else-if="thumb(it)" :src="thumb(it)" alt="" loading="lazy" decoding="async" draggable="false" @error="noThumb.add(pictureUrl('thumb', it))" />
              <Icon v-else :name="fileIcon(it)" :size="22" :stroke="1.7" :class="{ dir: it.dir }" />
            </span>
            <span class="pf-main"><b>{{ it.name }}</b><small>{{ details(it) }}</small></span>
            <button v-if="!picking" class="pf-more" aria-label="More" @click.stop="openMenuForAnchor($event.currentTarget, rowItems(it))"><Icon name="more" :size="18" /></button>
          </div>
        </div>
        <div v-if="!searching && listError" class="pu-empty">{{ listError }}</div>
        <div v-else-if="!searching && loaded && !rows.length" class="pu-empty">This folder is empty.</div>
      </div>
    </PhoneScreen>

    <nav v-if="active && picking" class="pf-bar">
      <button v-for="b in barItems" :key="b.label" :class="{ red: b.red }" :disabled="b.off" @click="b.run($event)"><Icon :name="b.icon" :size="21" /><span>{{ b.label }}</span></button>
    </nav>

    <input ref="fileInput" type="file" multiple hidden @change="onPicked" />
    <input ref="mediaInput" type="file" accept="image/*,video/*" multiple hidden @change="onPicked" />
  </div>
</template>

<style scoped>
.pf { padding-bottom: 70px; } /* room for the transfer card */
.pf-found { grid-column: 1 / -1; }
.pf-row { position: relative; display: flex; align-items: center; gap: 12px; min-height: 62px; padding: 10px 4px 10px 12px; }
.pf-row + .pf-row::before { content: ''; position: absolute; top: 0; left: 64px; right: 0; height: 1px; background: rgba(255, 255, 255, 0.07); }
.pf-row:active { background: var(--ph-card-2); }
.pf-row.on { background: var(--c-accent-soft); }
.pf-row.dim .pf-icon, .pf-row.dim .pf-main, .pf-tile.dim { opacity: 0.55; }
.pf-icon { width: 40px; height: 40px; flex: none; display: grid; place-items: center; border-radius: 10px; background: rgba(255, 255, 255, 0.05); color: var(--c-text-2); overflow: hidden; }
.pf-icon img, .pf-pic img { width: 100%; height: 100%; object-fit: cover; }
.dir { color: #7dd3fc; }
.pf-main { flex: 1; min-width: 0; }
.pf-main b, .pf-main small { display: block; }
.pf-main b { font-size: 15px; font-weight: 500; line-height: 1.35; overflow-wrap: anywhere; }
.pf-main small { margin-top: 2px; font-size: 12.5px; color: var(--c-text-3); overflow-wrap: anywhere; }
.pf-more { width: 44px; height: 44px; flex: none; display: grid; place-items: center; border: none; border-radius: 50%; background: none; color: var(--c-text-3); }
.pf-check { width: 22px; height: 22px; display: grid; place-items: center; border-radius: 50%; background: var(--c-accent); color: #fff; }
.pf-check.off { background: none; border: 2px solid #566176; color: transparent; }
.pf.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 12px 8px; }
.pf-tile { min-width: 0; padding: 0; border: none; background: none; color: var(--c-text-2); }
.pf-pic { position: relative; display: grid; place-items: center; aspect-ratio: 1; border-radius: 12px; background: var(--ph-card); overflow: hidden; }
.pf-pic .pf-check { position: absolute; right: 7px; bottom: 7px; }
.pf-tile.on .pf-pic { box-shadow: inset 0 0 0 3px var(--c-accent); }
.pf-tile.on img { opacity: 0.7; }
.pf-label { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; margin-top: 5px; font-size: 12px; line-height: 1.35; overflow: hidden; overflow-wrap: anywhere; }
.grid .pu-empty { grid-column: 1 / -1; }
/* In place of the bottom bar while selecting. */
.pf-bar { position: fixed; inset: auto 0 0; z-index: 66; height: var(--bar-h); display: flex; background: #131a28; border-top: 1px solid var(--c-border); }
.pf-bar button { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 3px; border: none; background: none; color: var(--c-text); font-size: 11px; }
.pf-bar .red { color: #f87171; }
.pf-bar button:disabled { opacity: 0.35; }
</style>
