<script setup>
import { nextTick, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import { nameDialog, submitName } from './useFiles'
import { conflict, resolveConflict } from './uploads'

const inputRef = ref(null)

watch(() => nameDialog.open, async (open) => {
  if (!open) return
  await nextTick()
  const el = inputRef.value
  if (!el) return
  el.focus()
  // Rename: select the name without its extension.
  const dot = nameDialog.name.lastIndexOf('.')
  el.setSelectionRange(0, nameDialog.item && !nameDialog.item.dir && dot > 0 ? dot : nameDialog.name.length)
})
</script>

<template>
  <BaseModal
    :open="nameDialog.open"
    :title="nameDialog.item ? 'Rename' : 'New Folder'"
    :error="nameDialog.error"
    form
    @close="nameDialog.open = false"
    @submit="submitName"
  >
    <label class="field">
      Name
      <input ref="inputRef" v-model="nameDialog.name" class="text-in" required autocomplete="off" spellcheck="false" />
    </label>
    <template #footer>
      <button type="button" class="btn" @click="nameDialog.open = false">Cancel</button>
      <button class="btn primary" :class="{ busy: nameDialog.busy }" :disabled="nameDialog.busy">{{ nameDialog.item ? 'Rename' : 'Create' }}</button>
    </template>
  </BaseModal>

  <BaseModal :open="conflict.open" title="Already exists" @close="resolveConflict('skip')">
    <p class="fd-text">A {{ conflict.folder ? 'folder' : 'file' }} named <b>{{ conflict.name }}</b> is already in this folder.</p>
    <label v-if="conflict.more" class="check"><input v-model="conflict.all" type="checkbox" />Do this for the other {{ conflict.more }} as well</label>
    <template #footer>
      <button class="btn" @click="resolveConflict('skip')">Skip</button>
      <button class="btn" @click="resolveConflict('keep')">Keep Both</button>
      <button v-if="!conflict.folder" class="btn primary" @click="resolveConflict('replace')">Replace</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.fd-text { font-size: var(--fs-md); line-height: 1.5; color: var(--c-text-2); overflow-wrap: anywhere; }
.fd-text b { color: var(--c-text); font-weight: 600; }
</style>
