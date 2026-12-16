<script setup>
import { nextTick, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import DestinationDialog from './DestinationDialog.vue'
import FolderTree from './FolderTree.vue'
import { nameDialog, submitName } from './useFiles'
import { conflict, resolveConflict } from './conflicts'

const TITLES = { folder: 'New Folder', rename: 'Rename', compress: 'Compress to ZIP' }
const BUTTONS = { folder: 'Create', rename: 'Rename', compress: 'Compress' }

const inputRef = ref(null)

watch(() => nameDialog.open, async (open) => {
  if (!open) return
  await nextTick()
  const el = inputRef.value
  if (!el) return
  el.focus()
  // Select the name without its extension.
  const dot = nameDialog.name.lastIndexOf('.')
  el.setSelectionRange(0, (nameDialog.mode === 'compress' || (nameDialog.mode === 'rename' && !nameDialog.items[0].dir)) && dot > 0 ? dot : nameDialog.name.length)
})
</script>

<template>
  <BaseModal
    :open="nameDialog.open"
    :title="TITLES[nameDialog.mode]"
    :width="nameDialog.mode === 'folder' ? 480 : 420"
    :error="nameDialog.error"
    form
    @close="nameDialog.open = false"
    @submit="submitName"
  >
    <label class="field">
      Name
      <input ref="inputRef" v-model="nameDialog.name" class="text-in" required autocomplete="off" spellcheck="false" />
    </label>
    <div v-if="nameDialog.mode === 'folder'" class="fd-where">
      <div class="fd-label">Create in <span>{{ nameDialog.dir }}</span></div>
      <FolderTree v-model="nameDialog.dir" v-model:read-only="nameDialog.readOnly" @error="(e) => (nameDialog.error = e)" />
    </div>
    <template #footer>
      <button type="button" class="btn" @click="nameDialog.open = false">Cancel</button>
      <button class="btn primary" :class="{ busy: nameDialog.busy }" :disabled="nameDialog.busy || nameDialog.readOnly">{{ BUTTONS[nameDialog.mode] }}</button>
    </template>
  </BaseModal>

  <DestinationDialog />

  <BaseModal :open="conflict.open" title="Already exists" @close="resolveConflict('skip')">
    <p class="fd-text">A {{ conflict.folder ? 'folder' : 'file' }} named <b>{{ conflict.name }}</b> is already in the folder.</p>
    <label v-if="conflict.more" class="check"><input v-model="conflict.all" type="checkbox" />Do this for the other {{ conflict.more }} as well</label>
    <template #footer>
      <button class="btn" @click="resolveConflict('skip')">Skip</button>
      <button class="btn" @click="resolveConflict('keep')">Keep Both</button>
      <button v-if="conflict.replace" class="btn primary" @click="resolveConflict('replace')">Replace</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.fd-where { display: flex; flex-direction: column; gap: 6px; }
.fd-label { font-size: var(--fs-sm); color: var(--c-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.fd-label span { color: var(--c-text); }
.fd-text { font-size: var(--fs-md); line-height: 1.5; color: var(--c-text-2); overflow-wrap: anywhere; }
.fd-text b { color: var(--c-text); font-weight: 600; }
</style>
