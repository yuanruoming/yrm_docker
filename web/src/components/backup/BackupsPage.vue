<script setup>
// Settings › Backup, for the window and the phone: where backups go and which there are.
import { computed, onMounted, watch } from 'vue'
import Icon from '../Icon.vue'
import NewBackupDialog from './NewBackupDialog.vue'
import PanelBackup from './PanelBackup.vue'
import ProjectBackupsDialog from './ProjectBackupsDialog.vue'
import {
  canceling, cancelBackup, changeFolder, folder, job, loadBackups, loaded, loadError, openNew, projects, running, saved, usable, viewed,
} from './useBackups'
import { timeAgo } from '../docker/useDocker'
import { groupBackups, lastText, stateText } from '../../lib/backup'
import { fileSize } from '../../lib/files'
import { isPhone } from '../../lib/phone'

const props = defineProps({ active: Boolean })
const emit = defineEmits(['restored'])
onMounted(loadBackups)
watch(() => props.active, (on) => { if (on) loadBackups() })

const rows = computed(() => groupBackups(projects.value, saved.value, running.value ? job.value.items : []))
</script>

<template>
  <div class="bp">
    <div v-if="!loaded" class="bp-empty">{{ loadError || 'Loading…' }}</div>
    <template v-else>
      <div class="card bp-to">
        <Icon name="disk" :size="18" />
        <div class="bp-to-text">
          <b>{{ folder.path || 'Choose where the backups are kept' }}</b>
          <small v-if="folder.problem" class="bad">{{ folder.problem }}</small>
          <small v-else-if="folder.path">{{ fileSize(folder.free) }} free{{ folder.sameDisk ? ' · Same disk as projects' : '' }}</small>
          <small v-else>Best on another disk than the projects.</small>
        </div>
        <button class="btn" :class="{ primary: !folder.path }" :disabled="running" @click="changeFolder">{{ folder.path ? 'Change' : 'Choose a Folder' }}</button>
      </div>

      <template v-if="isPhone">
        <button v-if="running" class="btn bp-go" :class="{ busy: canceling }" :disabled="canceling" @click="cancelBackup">Cancel</button>
        <button v-else class="btn primary bp-go" :disabled="!usable" @click="openNew">New Backup</button>
      </template>

      <template v-if="usable">
        <div class="bp-title">Projects</div>
        <div class="card">
          <div v-for="r in rows" :key="r.dir" class="bp-row">
            <div class="bp-text">
              <b>{{ r.name }}<em v-if="r.gone">Deleted project</em></b>
              <small v-if="r.item" :class="r.item.state">{{ stateText(r.item) }}</small>
              <small v-else>{{ lastText(r.backups, timeAgo) }}</small>
            </div>
            <button v-if="r.backups.length" class="btn small" :disabled="running" @click="viewed = r">Restore</button>
          </div>
          <div v-if="!rows.length" class="bp-empty">No backups in this folder yet</div>
        </div>
      </template>
    </template>

    <div class="bp-title">Panel settings</div>
    <PanelBackup @restored="emit('restored')" />
    <NewBackupDialog />
    <ProjectBackupsDialog />
  </div>
</template>

<style scoped>
.bp { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 2px; }
.bp > * { flex: none; }
.bp-empty { padding: 32px 0; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
.bp-title { margin: 6px 0 -4px 4px; font-size: var(--fs-sm); color: var(--c-text-3); }

.bp-to { display: flex; align-items: center; gap: 14px; padding: 13px 16px; }
.bp-to .ico { color: var(--c-accent-text); }
.bp-to-text { flex: 1; min-width: 0; }
.bp-to-text b { display: block; font-size: var(--fs-md); font-weight: 600; overflow-wrap: anywhere; }
.bp-to-text small { display: block; margin-top: 2px; font-size: var(--fs-sm); color: var(--c-text-3); }
.bp-to-text .bad { color: var(--c-danger-text); }

.bp-row { display: flex; align-items: center; gap: 14px; min-height: 56px; padding: 8px 16px; }
.bp-row + .bp-row { border-top: 1px solid var(--c-border); }
.bp-text { flex: 1; min-width: 0; }
.bp-text b { display: block; font-size: var(--fs-md); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bp-text em { margin-left: 10px; font-size: var(--fs-sm); font-style: normal; font-weight: 400; color: var(--c-text-3); }
.bp-text small { display: block; margin-top: 2px; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.bp-text .checking, .bp-text .preparing, .bp-text .stopping, .bp-text .packing, .bp-text .unpacking, .bp-text .starting, .bp-text .saving { color: var(--c-accent-text); }
.bp-text .done { color: var(--c-success-text); }
.bp-text .failed { color: var(--c-danger-text); }

.phone .bp { overflow: visible; }
.phone .bp :deep(.card) { border: none; border-radius: 18px; background: var(--ph-card); }
.phone .bp-to { flex-wrap: wrap; }
.phone .bp-to .btn, .phone .bp-go { flex: 1 0 100%; min-height: 46px; font-size: 14.5px; }
.phone .bp-go { flex: none; }
.phone .bp-title { margin-left: 16px; font-size: 13px; }
.phone .bp-to-text b, .phone .bp-text b { font-size: 15px; }
.phone .bp-to-text small, .phone .bp-text small, .phone .bp-text em { font-size: 13px; }
.phone .bp-row { min-height: 64px; }
.phone .bp-row .btn { min-height: 42px; padding: 0 16px; }
</style>
