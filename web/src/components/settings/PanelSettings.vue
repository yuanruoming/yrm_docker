<script setup>
import { computed, ref } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { toast } from '../../lib/toast'

// The panel's own settings in Settings › About: download one .zip, or upload one and pick what to restore.
// Restoring only writes files and settings; projects are not started.
const emit = defineEmits(['restored'])

const fileInput = ref(null)
const uploading = ref(false)
const restoring = ref(false)
const info = ref(null) // what the uploaded backup contains
const shown = ref({ projects: [] }) // the same, but stays while the dialog fades out
const pickHome = ref(true)
const picked = ref(new Set())

async function onFile(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  uploading.value = true
  try {
    const fd = new FormData()
    fd.append('file', file)
    const res = await apiFetch('/api/backup/inspect', { method: 'POST', body: fd })
    info.value = shown.value = res
    pickHome.value = true
    // Projects that already exist here are left alone unless ticked.
    picked.value = new Set(res.projects.filter((p) => p.allowed && !p.exists).map((p) => p.index))
  } catch (err) {
    toast.error(err.message || 'Could not read the backup.')
  } finally {
    uploading.value = false
  }
}

function toggle(p) {
  const s = new Set(picked.value)
  if (s.has(p.index)) s.delete(p.index)
  else s.add(p.index)
  picked.value = s
}

const nothingPicked = computed(() => !pickHome.value && picked.value.size === 0)

const created = computed(() => {
  if (!shown.value.created) return ''
  return new Date(shown.value.created * 1000).toLocaleString('en-US', {
    year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit',
  })
})

const plural = (n, one, many = `${one}s`) => `${n} ${n === 1 ? one : many}`

async function cancel() {
  info.value = null
  try { await apiFetch('/api/backup/pending', { method: 'DELETE' }) } catch { /* nothing to drop */ }
}

async function restore() {
  if (nothingPicked.value || restoring.value) return
  restoring.value = true
  try {
    const res = await apiFetch('/api/backup/restore', {
      method: 'POST',
      body: JSON.stringify({ home: pickHome.value, projects: [...picked.value] }),
    })
    const ok = res.restored || []
    const failed = res.failed || []
    if (failed.length) toast.error(`Could not restore ${failed.join('; ')}`)
    if (ok.length) toast.success(`Restored: ${ok.join(', ')}`)
    if (ok.includes('Home page')) emit('restored')
    info.value = null
  } catch (err) {
    toast.error(err.message || 'Restore failed.')
  } finally {
    restoring.value = false
  }
}
</script>

<template>
  <div>
    <span class="ps-key">Settings</span>
    <button class="btn small ps-first" :class="{ busy: uploading }" :disabled="uploading" @click="fileInput.click()">Restore from File…</button>
    <a class="btn small" href="/api/backup" download><Icon name="pull" :size="13" /><span>Download</span></a>
    <input ref="fileInput" type="file" accept=".zip,application/zip" hidden @change="onFile" />

    <BaseModal :open="!!info" title="Restore settings" :width="560" @close="cancel">
      <p class="ps-from">Backup from {{ created }}<template v-if="shown.version"> · {{ shown.version }}</template></p>
      <div class="ps-list">
        <label class="ps-item">
          <input v-model="pickHome" type="checkbox" />
          <span class="ps-name">Home page</span>
          <span class="ps-meta">{{ plural(shown.apps, 'app') }} · {{ plural(shown.categories, 'category', 'categories') }} · {{ plural(shown.wallpapers, 'wallpaper') }} · {{ plural(shown.icons, 'icon') }}</span>
        </label>
        <label v-for="p in shown.projects" :key="p.index" class="ps-item" :class="{ off: !p.allowed }">
          <input type="checkbox" :checked="picked.has(p.index)" :disabled="!p.allowed" @change="toggle(p)" />
          <span class="ps-name">{{ p.name }}</span>
          <span class="ps-meta">{{ p.dir }}</span>
          <span v-if="!p.allowed" class="badge">Outside stack roots</span>
          <span v-else-if="p.exists" class="badge">Overwrite</span>
        </label>
      </div>
      <template #footer>
        <button class="btn" :disabled="restoring" @click="cancel">Cancel</button>
        <button class="btn danger" :class="{ busy: restoring }" :disabled="nothingPicked || restoring" @click="restore">Restore</button>
      </template>
    </BaseModal>
  </div>
</template>

<style scoped>
.ps-key { width: 76px; flex: none; color: var(--c-text-3); }
.ps-first { margin-left: auto; }
a.btn { text-decoration: none; }
.ps-from { font-size: var(--fs-sm); color: var(--c-text-2); }
.ps-list { max-height: min(380px, 48vh); overflow-y: auto; }
.ps-item { display: flex; align-items: center; gap: 12px; min-height: 40px; padding: 6px 0; font-size: var(--fs-md); cursor: pointer; }
.ps-item + .ps-item { border-top: 1px solid var(--c-border); }
.ps-item.off { cursor: default; opacity: 0.6; }
.ps-item input { width: auto; flex: none; accent-color: var(--c-accent); }
.ps-name { flex: none; min-width: 120px; }
.ps-meta { flex: 1; min-width: 0; font-size: var(--fs-sm); color: var(--c-text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.phone .btn { min-height: 38px; }
.phone .ps-key { width: auto; }
.phone .ps-item { flex-wrap: wrap; gap: 2px 12px; min-height: 54px; font-size: 15px; }
.phone .ps-item input { width: 19px; height: 19px; }
.phone .ps-name { flex: 1; min-width: 0; }
.phone .ps-meta { order: 1; flex: 1 0 100%; padding-left: 31px; white-space: normal; overflow-wrap: anywhere; }
</style>
