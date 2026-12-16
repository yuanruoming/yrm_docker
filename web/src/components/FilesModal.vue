<script setup>
// Files window: one sidebar entry per folder in FILE_ROOTS. State and actions are in files/useFiles.js.
import { computed, ref, watch } from 'vue'
import WindowShell from './WindowShell.vue'
import ActionMenu from './ActionMenu.vue'
import Icon from './Icon.vue'
import FileList from './files/FileList.vue'
import FileDialogs from './files/FileDialogs.vue'
import PhotoViewer from './files/PhotoViewer.vue'
import VideoViewer from './files/VideoViewer.vue'
import PdfViewer from './files/PdfViewer.vue'
import TextViewer from './files/TextViewer.vue'
import { breadcrumbs, favoriteLabels, fileSize, plural } from '../lib/files'
import { openContextMenu, openMenuForAnchor } from '../lib/menu'
import { toast } from '../lib/toast'
import { fromDrop, fromFolderInput } from './files/drop'
import { favoriteItem, favorites } from './files/favorites'
import { found, search, searching } from './files/search'
import { addUploads, addUploadTree } from './files/uploads'
import {
  activeRoot, can, canBack, canForward, deleteItems, download, expand, forgetVisited, isExpanded, items, labelOf, layout, leaveSearch, moreItems, openFolder,
  openNewFolder, path, refresh, roots, searchFor, selection, setLayout, step, writable,
} from './files/useFiles'

const props = defineProps({ open: Boolean })
const emit = defineEmits(['close'])

const VIEWS = [{ name: 'list', icon: 'list' }, { name: 'grid', icon: 'apps' }]

const FAV = 'favorite:'
const nav = computed(() => [
  ...roots.value.map((r) => ({ key: r.path, label: labelOf(r.path), icon: 'disk' })),
  ...(favorites.value.length ? [{ heading: 'Favorites' }] : []),
  ...favoriteLabels(favorites.value).map((f) => ({ key: FAV + f.path, label: f.label, icon: 'folder' })),
])
const activeNav = computed(() => (favorites.value.includes(path.value) ? FAV + path.value : activeRoot.value))
const openNav = (key) => openFolder(key.startsWith(FAV) ? key.slice(FAV.length) : key)
function navMenu(ev, key) {
  if (key.startsWith(FAV)) openContextMenu(ev, [favoriteItem(key.slice(FAV.length))])
}

// Deep folders: the middle of the path moves into a … menu.
const crumbs = computed(() => (activeRoot.value ? breadcrumbs(path.value, activeRoot.value, labelOf(activeRoot.value)) : []))
const hiddenCrumbs = computed(() => (crumbs.value.length > 4 ? crumbs.value.slice(1, -2) : []))
const tailCrumbs = computed(() => (crumbs.value.length > 4 ? crumbs.value.slice(-2) : crumbs.value.slice(1)))

function openHidden(ev) {
  openMenuForAnchor(ev.currentTarget, hiddenCrumbs.value.map((c) => ({ label: c.name, icon: 'folder', action: () => openFolder(c.path) })))
}

const moreMenu = computed(() => [
  ...moreItems(selection.value),
  { sep: true },
  writable.value && { label: 'Upload Folder…', icon: 'upload', action: () => folderInput.value.click() },
])

const footer = computed(() => {
  const list = selection.value
  if (!list.length && searching.value) {
    if (search.running) return found.value.length ? `Searching… ${found.value.length} found` : 'Searching…'
    return search.more ? `First ${found.value.length} results. Type more of the name to see others.` : plural(found.value.length, 'result')
  }
  if (!list.length) return plural(items.value.length, 'item')
  const size = list.some((i) => i.dir) ? '' : ` · ${fileSize(list.reduce((sum, i) => sum + i.size, 0))}`
  return `${list.length} selected${size}`
})

const folderInput = ref(null)
const fileInput = ref(null)
let uploadTo = null // folder in the list, or null for the open one

function pickFiles(folder = null) {
  uploadTo = folder
  fileInput.value.click()
}
function onPicked(ev) {
  const picked = [...ev.target.files]
  ev.target.value = '' // the same file can be chosen again
  if (!picked.length) return
  addUploads(uploadTo?.path || path.value, picked)
  if (uploadTo && !isExpanded(uploadTo.path)) expand(uploadTo)
}

function onFolderPicked(ev) {
  const picked = [...ev.target.files]
  ev.target.value = ''
  if (picked.length) addUploadTree(path.value, fromFolderInput(picked))
}

async function onDrop(dataTransfer) {
  const dir = path.value
  try {
    await addUploadTree(dir, await fromDrop(dataTransfer))
  } catch (e) {
    toast.error(`Could not read what was dropped: ${e.message}`)
  }
}

// A file dropped next to the list would otherwise replace the page.
const ignoreDrop = (e) => { if (e.dataTransfer?.types.includes('Files')) e.preventDefault() }

watch(() => props.open, (on) => {
  const listen = on ? 'addEventListener' : 'removeEventListener'
  window[listen]('dragover', ignoreDrop)
  window[listen]('drop', ignoreDrop)
  if (on) {
    refresh()
  } else {
    leaveSearch()
    forgetVisited()
  }
}, { immediate: true })

const onEscape = () => (searching.value ? leaveSearch() : emit('close'))

const spinning = ref(false)
async function reload() {
  if (spinning.value) return
  spinning.value = true
  await Promise.all([refresh(), new Promise((r) => setTimeout(r, 700))])
  spinning.value = false
}
</script>

<template>
  <WindowShell :open="open" logo="files" title="Files" :nav="nav" :active="activeNav" :escape="onEscape" @select="openNav" @menu="navMenu" @close="emit('close')">
    <template #heading>
      <span class="nav-btns">
        <button class="icon-btn back" :disabled="!canBack" @click="step(-1)"><Icon name="chevron" :size="16" /></button>
        <button class="icon-btn fwd" :disabled="!canForward" @click="step(1)"><Icon name="chevron" :size="16" /></button>
        <button class="icon-btn reload" :class="{ spinning }" :disabled="spinning" @click="reload"><Icon name="restart" :size="14" /></button>
      </span>
      <span class="crumbs">
        <button v-if="crumbs.length" class="crumb root" :class="{ cur: crumbs.length === 1 }" @click="openFolder(crumbs[0].path)">{{ crumbs[0].name }}</button>
        <template v-if="hiddenCrumbs.length">
          <Icon name="chevron" :size="13" class="crumb-sep" />
          <button class="crumb" @click="openHidden">…</button>
        </template>
        <template v-for="(c, i) in tailCrumbs" :key="c.path">
          <Icon name="chevron" :size="13" class="crumb-sep" />
          <button class="crumb" :class="{ cur: i === tailCrumbs.length - 1 }" @click="openFolder(c.path)">{{ c.name }}</button>
        </template>
      </span>
    </template>

    <div class="fm">
      <div class="fm-tools">
        <button class="btn primary small" :disabled="!writable" @click="pickFiles()"><Icon name="upload" :size="13" /><span>Upload</span></button>
        <button class="btn small" :disabled="!roots.some((r) => r.available)" @click="openNewFolder()"><Icon name="folder-plus" :size="13" /><span>New Folder</span></button>
        <span class="fm-sep"></span>
        <button class="btn small" :disabled="!can.download(selection)" @click="download(selection)"><Icon name="pull" :size="13" /><span>Download</span></button>
        <button class="btn small" :disabled="!can.remove(selection)" @click="deleteItems(selection)"><Icon name="trash" :size="13" /><span>Delete</span></button>
        <ActionMenu :items="moreMenu" :disabled="!moreMenu.some((i) => i && !i.sep)" />
        <span class="fm-search">
          <Icon name="search" :size="13" />
          <input class="text-in" type="text" :value="search.text" placeholder="Search this folder" autocomplete="off" spellcheck="false" @input="searchFor($event.target.value)" />
          <button v-if="search.text" class="icon-btn" tabindex="-1" @click="leaveSearch"><Icon name="x" :size="13" /></button>
        </span>
        <span class="fm-views">
          <button v-for="v in VIEWS" :key="v.name" :class="{ on: layout === v.name }" @click="setLayout(v.name)"><Icon :name="v.icon" :size="14" /></button>
        </span>
        <input ref="fileInput" type="file" multiple hidden @change="onPicked" />
        <input ref="folderInput" type="file" webkitdirectory hidden @change="onFolderPicked" />
      </div>
      <FileList @upload="pickFiles" @upload-folder="folderInput.click()" @drop-files="onDrop" />
      <div class="fm-foot">
        {{ footer }}
      </div>
    </div>
  </WindowShell>

  <FileDialogs />
  <PhotoViewer />
  <VideoViewer />
  <PdfViewer />
  <TextViewer />
</template>

<style scoped>
.fm { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
.fm-tools { flex: none; display: flex; align-items: center; gap: 8px; }
.fm-sep { width: 1px; height: 18px; background: var(--c-border-strong); margin: 0 2px; }
.fm-search { position: relative; flex: 0 1 240px; min-width: 120px; margin-left: auto; }
.fm-search > .ico { position: absolute; left: 10px; top: calc(50% - 6.5px); color: var(--c-text-3); pointer-events: none; }
.fm-search .text-in { height: 30px; padding: 0 30px; font-size: var(--fs-sm); }
.fm-search .icon-btn { position: absolute; right: 3px; top: 3px; width: 24px; height: 24px; }
.fm-views { flex: none; display: flex; padding: 2px; border: 1px solid var(--c-border); border-radius: var(--r-md); }
.fm-views button { display: grid; place-items: center; width: 32px; height: 24px; border: none; border-radius: 7px; background: none; color: var(--c-text-3); cursor: pointer; }
.fm-views button:hover { color: var(--c-text); }
.fm-views button.on { background: var(--c-surface-2); color: var(--c-text); }
.fm-foot { flex: none; height: 16px; font-size: 12px; color: var(--c-text-3); padding: 0 4px; }
.nav-btns { display: flex; flex: none; gap: 2px; margin-left: -6px; }
.nav-btns .icon-btn:disabled { opacity: 0.35; cursor: default; }
.back :deep(svg) { transform: rotate(90deg); }
.fwd :deep(svg) { transform: rotate(-90deg); }
.crumbs {
  flex: 1;
  display: flex;
  align-items: center;
  min-width: 0;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--c-border);
  border-radius: var(--r-md);
  background: var(--c-input);
  font-size: var(--fs-md);
  font-weight: 500;
}
.crumb {
  border: none;
  background: none;
  padding: 2px 5px;
  border-radius: 6px;
  color: var(--c-text-2);
  font: inherit;
  cursor: pointer;
  max-width: 240px;
  min-width: 20px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.crumb.root { margin-left: -5px; flex: none; }
.crumb:hover { color: #fff; background: var(--c-hover); }
.crumb.cur { color: var(--c-text); }
.crumb-sep { transform: rotate(-90deg); color: var(--c-text-3); }
.reload.spinning :deep(svg) { animation: reload-spin 0.7s linear; }
@keyframes reload-spin { to { transform: rotate(360deg); } }
</style>
