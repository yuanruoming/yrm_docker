<script setup>
// The backups of one project, and the choice of what to restore from one of them.
import { computed, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { backupsOf, closeRestore, deleteBackup, downloadUrl, openRestore, restore, running, startRestore, viewed } from './useBackups'
import { contentsOf } from '../../lib/backup'
import { fileSize, fileTime } from '../../lib/files'

const list = computed(() => (viewed.value ? backupsOf(viewed.value.dir) : []))
watch(list, (l) => { if (viewed.value && !l.length) close() })

const shown = ref({ name: '', dir: '' }) // stays while the dialog fades out
watch(viewed, (v) => { if (v) shown.value = v })

function close() {
  closeRestore()
  viewed.value = null
}

const picking = computed(() => !!restore.backup)
const usable = (part) => !part.problem
const nothing = computed(() => !restore.config && !restore.parts.length)
// A project that is gone cannot come back without its compose file.
const needsConfig = computed(() => !!restore.plan && !restore.plan.exists)
function toggle(id) {
  restore.parts = restore.parts.includes(id) ? restore.parts.filter((x) => x !== id) : [...restore.parts, id]
}
const note = computed(() => {
  const p = restore.plan
  if (!p) return ''
  if (!p.exists) return `${p.project} is created again, but not started.`
  return `What is ticked replaces what is there now.${p.running && restore.parts.length ? ` ${p.project} is stopped meanwhile.` : ''}`
})
</script>

<template>
  <BaseModal
    :open="!!viewed" :width="560" :form="picking" :error="picking ? restore.error : null"
    :title="picking ? `Restore ${shown.name}` : `Backups of ${shown.name}`" @close="close" @submit="startRestore"
  >
    <template v-if="picking">
      <p class="pb-date">{{ fileTime(restore.backup.created * 1000) }}</p>
      <div v-if="!restore.plan" class="pb-wait">{{ restore.error ? '' : 'Loading…' }}</div>
      <template v-else>
        <div class="pb-parts">
          <label :class="{ off: restore.plan.config.problem }">
            <input v-model="restore.config" type="checkbox" :disabled="!!restore.plan.config.problem || needsConfig" />
            <Icon name="file" :size="14" /><span class="pb-part">YAML + .env</span><small>{{ restore.plan.config.problem }}</small>
          </label>
          <label v-for="part in restore.plan.parts" :key="part.id" :class="{ off: part.problem }">
            <input type="checkbox" :checked="usable(part) && restore.parts.includes(part.id)" :disabled="!usable(part)" @change="toggle(part.id)" />
            <Icon :name="part.kind === 'volume' ? 'database' : part.kind === 'files' ? 'file' : 'folder'" :size="14" />
            <span class="pb-part">{{ part.label }}</span><small>{{ part.problem }}</small>
          </label>
        </div>
        <p class="pb-note">{{ note }}</p>
        <label v-if="restore.plan.exists" class="pb-first"><input v-model="restore.first" type="checkbox" />Back up the current state first</label>
      </template>
    </template>

    <div v-else class="pb-list">
      <div v-for="b in list" :key="b.path" class="pb-item">
        <div class="pb-text">
          <b>{{ fileTime(b.created * 1000) }}</b>
          <small>{{ contentsOf(b) }}</small>
        </div>
        <span class="pb-size">{{ fileSize(b.size) }}</span>
        <button type="button" class="btn small" :disabled="running" @click="openRestore(b)">Restore</button>
        <a class="icon-btn" :href="downloadUrl(b)" download aria-label="Download"><Icon name="pull" :size="15" /></a>
        <button type="button" class="icon-btn" :disabled="running" aria-label="Delete" @click="deleteBackup(b)"><Icon name="trash" :size="15" /></button>
      </div>
    </div>

    <template #footer>
      <template v-if="picking">
        <button type="button" class="btn" @click="closeRestore">Back</button>
        <button type="submit" class="btn primary" :class="{ busy: restore.busy }" :disabled="!restore.plan || nothing || running || restore.busy">Restore</button>
      </template>
      <button v-else type="button" class="btn" @click="close">Close</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.pb-list { max-height: min(440px, 52vh); overflow-y: auto; margin: 0 -8px; padding: 0 8px; }
.pb-item { display: flex; align-items: center; gap: 10px; min-height: 52px; padding: 6px 0; }
.pb-item + .pb-item { border-top: 1px solid var(--c-border); }
.pb-text { flex: 1; min-width: 0; }
.pb-text b { display: block; font-size: var(--fs-md); font-weight: 500; font-variant-numeric: tabular-nums; }
.pb-text small { display: block; margin-top: 1px; font-size: var(--fs-xs); color: var(--c-text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pb-size { margin-right: 6px; font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.pb-item .icon-btn + .icon-btn { margin-left: -6px; }

.pb-date { margin: 0 0 8px; font-size: var(--fs-md); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.pb-wait { min-height: 120px; padding-top: 40px; text-align: center; font-size: var(--fs-sm); color: var(--c-text-3); }
.pb-parts { max-height: min(300px, 36vh); overflow-y: auto; }
.pb-parts label, .pb-first { display: flex; align-items: center; gap: 9px; min-height: 32px; font-size: var(--fs-md); cursor: pointer; }
.pb-parts label.off { color: var(--c-text-3); cursor: default; }
.pb-parts .ico { color: var(--c-text-3); }
.pb-parts small { font-size: var(--fs-sm); color: var(--c-text-3); }
.pb-part { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.pb-parts input, .pb-first input { width: auto; flex: none; accent-color: var(--c-accent); }
.pb-note { margin: 10px 0 6px; font-size: var(--fs-sm); color: var(--c-text-2); }

.phone .pb-item { flex-wrap: wrap; gap: 4px 8px; padding: 10px 0; }
.phone .pb-text { flex: 1 0 100%; }
.phone .pb-text b { font-size: 15px; }
.phone .pb-text small { font-size: 13px; white-space: normal; }
.phone .pb-size { flex: 1; }
.phone .pb-item .btn { min-height: 42px; padding: 0 16px; }
.phone .pb-item .icon-btn { width: 42px; height: 42px; }
.phone .pb-parts label, .phone .pb-first { min-height: 44px; font-size: 15px; }
.phone .pb-parts input, .phone .pb-first input { width: 19px; height: 19px; }
</style>
