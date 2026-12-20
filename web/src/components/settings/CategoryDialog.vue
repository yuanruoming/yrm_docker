<script setup>
// New / Rename Category. create() and rename() resolve to the saved category, null when cancelled.
// Also the menu of a category heading in Settings › Apps.
import { ref } from 'vue'
import BaseModal from '../BaseModal.vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { appsChanged } from '../../lib/homeApps'
import { toast } from '../../lib/toast'

const open = ref(false)
const category = ref(null) // the one being renamed, null for a new one
const name = ref('')
const error = ref('')
const busy = ref(false)
let finish = null

function ask(c) {
  finish?.(null)
  category.value = c
  name.value = c?.name || ''
  error.value = ''
  open.value = true
  return new Promise((resolve) => { finish = resolve })
}

function close(result = null) {
  open.value = false
  finish?.(result)
  finish = null
}

async function save() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  const c = category.value
  try {
    const saved = await apiFetch(c ? `/api/categories/${c.id}` : '/api/categories', {
      method: c ? 'PUT' : 'POST',
      body: JSON.stringify({ ...c, name: name.value.trim() }),
    })
    if (c) toast.success('Saved')
    appsChanged.value++
    close(saved)
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

async function remove(c) {
  if (!(await confirmDialog({
    title: 'Delete category?',
    message: `"${c.name}" will be deleted. Its apps are kept and move to Other.`,
    confirmText: 'Delete',
    danger: true,
  }))) return
  try {
    await apiFetch(`/api/categories/${c.id}`, { method: 'DELETE' })
    toast.success(`${c.name} deleted`, { name: c.name })
    appsChanged.value++
  } catch (e) {
    toast.error(`Could not delete ${c.name}: ${e.message}`, { name: c.name })
  }
}

const menu = (c) => [
  { label: 'Rename', icon: 'edit', action: () => ask(c) },
  { label: 'Delete', icon: 'trash', danger: true, action: () => remove(c) },
]

defineExpose({ create: () => ask(null), menu })
</script>

<template>
  <BaseModal :open="open" :title="category ? 'Rename Category' : 'New Category'" :width="380" form :error="error" @close="close()" @submit="save">
    <label class="field">
      <span>Name</span>
      <input v-model="name" class="text-in" placeholder="Media" required maxlength="20" autocomplete="off" />
    </label>
    <template #footer>
      <button type="button" class="btn" @click="close()">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy }" :disabled="busy">Save</button>
    </template>
  </BaseModal>
</template>
