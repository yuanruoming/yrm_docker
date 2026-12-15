<script setup>
// Files window: one sidebar entry per folder in FILE_ROOTS. State and actions are in files/useFiles.js.
import { computed, ref, watch } from 'vue'
import WindowShell from './WindowShell.vue'
import ActionMenu from './ActionMenu.vue'
import Icon from './Icon.vue'
import FileList from './files/FileList.vue'
import FileDialogs from './files/FileDialogs.vue'
import UploadPanel from './files/UploadPanel.vue'
import { breadcrumbs, fileSize, plural } from '../lib/files'
import { openMenuForAnchor } from '../lib/menu'
import { addUploads } from './files/uploads'
import {
  activeRoot, canBack, canDownload, canForward, deleteItem, download, items, labelOf, openFolder, openNewFolder,
  openRename, path, refresh, roots, selectedItem, space, step, writable,
} from './files/useFiles'

const props = defineProps({ open: Boolean })
const emit = defineEmits(['close'])

const nav = computed(() => roots.value.map((r) => ({ key: r.path, label: labelOf(r.path), icon: 'disk' })))

// Deep folders: the middle of the path moves into a … menu.
const crumbs = computed(() => (activeRoot.value ? breadcrumbs(path.value, activeRoot.value, labelOf(activeRoot.value)) : []))
const hiddenCrumbs = computed(() => (crumbs.value.length > 4 ? crumbs.value.slice(1, -2) : []))
const tailCrumbs = computed(() => (crumbs.value.length > 4 ? crumbs.value.slice(-2) : crumbs.value.slice(1)))

function openHidden(ev) {
  openMenuForAnchor(ev.currentTarget, hiddenCrumbs.value.map((c) => ({ label: c.name, icon: 'folder', action: () => openFolder(c.path) })))
}

const moreMenu = computed(() => {
  const item = selectedItem.value
  return item && !item.locked ? [{ label: 'Rename…', icon: 'edit', action: () => openRename(item) }] : []
})

const fileInput = ref(null)
function onPicked(ev) {
  const picked = [...ev.target.files]
  ev.target.value = '' // the same file can be chosen again
  if (picked.length) addUploads(path.value, picked)
}

watch(() => props.open, (on) => { if (on) refresh() }, { immediate: true })

const spinning = ref(false)
async function reload() {
  if (spinning.value) return
  spinning.value = true
  await Promise.all([refresh(), new Promise((r) => setTimeout(r, 700))])
  spinning.value = false
}
</script>

<template>
  <WindowShell :open="open" logo="files" title="Files" :nav="nav" :active="activeRoot" @select="(p) => openFolder(p)" @close="emit('close')">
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
        <button class="btn primary small" :disabled="!writable" @click="fileInput.click()"><Icon name="upload" :size="13" /><span>Upload</span></button>
        <button class="btn small" :disabled="!writable" @click="openNewFolder"><Icon name="folder-plus" :size="13" /><span>New Folder</span></button>
        <span class="fm-sep"></span>
        <button class="btn small" :disabled="!selectedItem || !canDownload(selectedItem)" @click="download(selectedItem)"><Icon name="pull" :size="13" /><span>Download</span></button>
        <button class="btn small" :disabled="!selectedItem || selectedItem.locked" @click="deleteItem(selectedItem)"><Icon name="trash" :size="13" /><span>Delete</span></button>
        <ActionMenu :items="moreMenu" :disabled="!moreMenu.length" />
        <input ref="fileInput" type="file" multiple hidden @change="onPicked" />
      </div>
      <FileList @upload="fileInput.click()" />
      <UploadPanel />
      <div class="fm-foot">
        <span>{{ plural(items.length, 'item') }}</span>
        <span v-if="space">{{ fileSize(space.free) }} free of {{ fileSize(space.total) }}</span>
      </div>
    </div>
  </WindowShell>

  <FileDialogs />
</template>

<style scoped>
.fm { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
.fm-tools { flex: none; display: flex; align-items: center; gap: 8px; }
.fm-sep { width: 1px; height: 18px; background: var(--c-border-strong); margin: 0 2px; }
.fm-foot { flex: none; height: 16px; display: flex; justify-content: space-between; font-size: 12px; color: var(--c-text-3); padding: 0 4px; }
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
