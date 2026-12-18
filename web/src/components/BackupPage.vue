<script setup>
import { computed, ref } from 'vue'
import Icon from './Icon.vue'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import { toast } from '../lib/toast'

// Settings › Backup: download one .zip, or upload one and pick what to restore.
// Restoring only writes files and settings; projects are not started.
const emit = defineEmits(['restored'])

const fileInput = ref(null)
const uploading = ref(false)
const restoring = ref(false)
const info = ref(null) // what the uploaded backup contains
const pickHome = ref(true)
const picked = ref(new Set())

function chooseFile() {
  fileInput.value?.click()
}

async function onFile(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  uploading.value = true
  try {
    const fd = new FormData()
    fd.append('file', file)
    const res = await apiFetch('/api/backup/inspect', { method: 'POST', body: fd })
    info.value = res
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

const overwrites = computed(() => (info.value?.projects || []).filter((p) => p.exists && picked.value.has(p.index)))
const nothingPicked = computed(() => !pickHome.value && picked.value.size === 0)

const created = computed(() => {
  if (!info.value?.created) return ''
  return new Date(info.value.created * 1000).toLocaleString('en-US', {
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
  const parts = []
  if (pickHome.value) parts.push('Your apps, categories and home page settings are replaced. Your account is not changed.')
  if (overwrites.value.length) parts.push(`The compose file and .env of ${overwrites.value.map((p) => p.name).join(', ')} are overwritten.`)
  parts.push('Nothing is started; start projects from Docker when you are ready.')
  if (!(await confirmDialog({ title: 'Restore from backup?', message: parts.join(' '), confirmText: 'Restore', danger: pickHome.value || overwrites.value.length > 0 }))) return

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
  <div class="page backup">
    <div class="card bk-rows">
      <div class="bk-row">
        <div class="bk-icon"><Icon name="pull" :size="18" /></div>
        <div class="bk-text">
          <h4>Back Up</h4>
          <p>Apps, settings, wallpapers, and the compose file and .env of every project. Container data is not included.</p>
          <p>.env files can hold passwords, so keep the file somewhere safe.</p>
        </div>
        <div class="bk-btns">
          <a class="btn primary" href="/api/backup" download><Icon name="pull" :size="14" /><span>Download Backup</span></a>
        </div>
      </div>
      <div class="bk-row">
        <div class="bk-icon"><Icon name="restart" :size="18" /></div>
        <div class="bk-text">
          <h4>Restore</h4>
          <p v-if="!info">Choose a backup, then pick what to bring back.</p>
          <p v-else>Backup from {{ created }}<template v-if="info.version"> · {{ info.version }}</template>. Tick what to restore.</p>
        </div>
        <div class="bk-btns">
          <template v-if="info">
            <button class="btn" :disabled="restoring" @click="cancel">Cancel</button>
            <button class="btn primary" :disabled="nothingPicked || restoring" @click="restore">Restore Selected</button>
          </template>
          <button v-else class="btn" :disabled="uploading" @click="chooseFile">
            <span v-if="uploading" class="bk-spin"></span>
            <span>Choose Backup File…</span>
          </button>
        </div>
      </div>
    </div>

    <div v-if="info" class="card bk-list">
      <label class="bk-item">
        <input v-model="pickHome" type="checkbox" />
        <span class="bk-name">Home page</span>
        <span class="bk-meta">{{ plural(info.apps, 'app') }} · {{ plural(info.categories, 'category', 'categories') }} · {{ plural(info.wallpapers, 'wallpaper') }} · {{ plural(info.icons, 'icon') }}</span>
      </label>
      <div v-if="info.projects.length" class="bk-sub">Compose projects</div>
      <label v-for="p in info.projects" :key="p.index" class="bk-item" :class="{ off: !p.allowed }">
        <input type="checkbox" :checked="picked.has(p.index)" :disabled="!p.allowed" @change="toggle(p)" />
        <span class="bk-name">{{ p.name }}</span>
        <span class="bk-meta">{{ p.dir }}</span>
        <span v-if="p.env" class="bk-tag">.env</span>
        <span v-if="!p.allowed" class="bk-tag warn">Outside stack roots</span>
        <span v-else-if="p.exists" class="bk-tag">Exists</span>
      </label>
    </div>
    <input ref="fileInput" type="file" accept=".zip,application/zip" hidden @change="onFile" />
  </div>
</template>

<style scoped>
.bk-rows { flex: none; }
.bk-row { display: flex; align-items: center; gap: 16px; padding: 16px 18px; }
.bk-row + .bk-row { border-top: 1px solid var(--c-border); }
.bk-icon {
  width: 36px;
  height: 36px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 10px;
  background: var(--c-accent-soft);
  color: var(--c-accent-text);
}
.bk-text { flex: 1; min-width: 0; }
.bk-text h4 { font-size: 14px; font-weight: 600; margin-bottom: 3px; }
.bk-text p { font-size: 12.5px; line-height: 1.5; color: var(--c-text-3); }
.bk-btns { flex: none; display: flex; gap: 8px; }
.bk-btns .btn { text-decoration: none; }
/* The contents list takes the rest of the page and scrolls inside. */
.bk-list { flex: 1; min-height: 0; overflow-y: auto; padding: 6px 0; }
.bk-sub { padding: 12px 18px 4px; font-size: 11px; color: var(--c-text-3); }
.bk-item { display: flex; align-items: center; gap: 12px; padding: 9px 18px; font-size: 13px; cursor: pointer; min-width: 0; }
.bk-item:hover { background: var(--c-hover); }
.bk-item.off { cursor: default; opacity: 0.6; }
.bk-item input { width: auto; accent-color: var(--c-accent); flex: none; }
.bk-name { flex: none; min-width: 120px; color: var(--c-text); }
.bk-meta { flex: 1; min-width: 0; color: var(--c-text-3); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bk-tag { flex: none; font-size: 10.5px; padding: 1px 7px; border-radius: 999px; background: rgba(148, 163, 184, 0.14); color: #94a3b8; }
.bk-tag.warn { background: rgba(245, 158, 11, 0.16); color: var(--c-warn-text); }
.bk-spin {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  border: 2px solid rgba(255, 255, 255, 0.25);
  border-top-color: #fff;
  animation: bk-spin 0.8s linear infinite;
}
@keyframes bk-spin { to { transform: rotate(360deg); } }

.phone .bk-row { flex-wrap: wrap; align-items: flex-start; gap: 12px 14px; padding: 16px; }
.phone .bk-text h4 { font-size: 15.5px; }
.phone .bk-text p { font-size: 13.5px; }
.phone .bk-text p + p { margin-top: 6px; }
.phone .bk-btns { flex: 1 0 100%; }
.phone .bk-btns .btn { flex: 1; min-height: 46px; font-size: 14.5px; }
.phone .bk-list { flex: none; }
.phone .bk-item { flex-wrap: wrap; gap: 2px 12px; min-height: 54px; padding: 9px 16px; font-size: 15px; }
.phone .bk-item input { width: 19px; height: 19px; }
.phone .bk-name { flex: 1; min-width: 0; }
.phone .bk-meta { order: 1; flex: 1 0 100%; padding-left: 31px; white-space: normal; overflow-wrap: anywhere; }
</style>
