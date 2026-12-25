<script setup>
// Settings › Backup, for the window and the phone: how the backups are doing, and where they go.
import { computed, onMounted, watch } from 'vue'
import Icon from '../Icon.vue'
import ActionMenu from '../ActionMenu.vue'
import NewBackupDialog from './NewBackupDialog.vue'
import {
  canceling, cancelBackup, changeFolder, deleteSchedule, editSchedule, failed, folder, job, loadBackups, loaded, loadError,
  running, runs, runSchedule, saved, schedules, tab, toggleSchedule, usable,
} from './useBackups'
import { nowTick } from '../docker/useDocker'
import { backupState, dayTime, jobProgress, nextRun, runText, scheduleText, scheduleTitle, stateText } from '../../lib/backup'
import { fileSize } from '../../lib/files'

const props = defineProps({ active: Boolean })
function show() {
  tab.value = 'overview'
  loadBackups()
}
onMounted(show)
watch(() => props.active, (on) => { if (on) show() })

const at = (seconds) => dayTime(seconds, Math.max(nowTick.value, seconds * 1000))
const state = computed(() => backupState({ problem: folder.value.problem, failed: failed.value, saved: saved.value.length, schedules: schedules.value, runs: runs.value }))
const next = computed(() => nextRun(schedules.value))
// Shows a scheduled backup that starts while the page is open.
watch(nowTick, (t) => { if (props.active && next.value && t > next.value * 1000 + 25000) loadBackups() })
const menu = (s) => [
  { label: 'Run Now', icon: 'play', disabled: running.value || !usable.value, action: () => runSchedule(s) },
  { label: 'Edit', icon: 'edit', action: () => editSchedule(s) },
  { label: 'Delete', icon: 'trash', danger: true, action: () => deleteSchedule(s) },
]
const progress = computed(() => jobProgress(job.value.items))
const KINDS = { backup: 'Manual', schedule: 'Scheduled', restore: 'Import' }
const ENDS = { canceled: 'Canceled', skipped: 'Skipped' }
const ICONS = { done: 'check', failed: 'x' }
</script>

<template>
  <div class="bp">
    <div v-if="!loaded" class="bp-empty">{{ loadError || 'Loading…' }}</div>
    <template v-else>
      <div class="seg bp-tabs">
        <button :class="{ on: tab === 'overview' }" @click="tab = 'overview'">Overview</button>
        <button :class="{ on: tab === 'manage' }" @click="tab = 'manage'">Manage</button>
      </div>

      <template v-if="tab === 'overview'">
        <div v-if="running" class="card bp-state">
          <span class="bp-dot"><Icon name="archive" :size="20" /></span>
          <div class="bp-text">
            <b>{{ job.kind === 'restore' ? `Importing ${progress.item.name}` : `Backing up ${progress.number} of ${job.items.length}` }}</b>
            <small>{{ job.kind === 'restore' ? '' : `${progress.item.name} · ` }}{{ stateText(progress.item) }}</small>
          </div>
          <button class="btn small" :class="{ busy: canceling }" :disabled="canceling" @click="cancelBackup">Cancel</button>
          <div class="bp-bar"><i :style="{ width: `${progress.part * 100}%` }"></i></div>
        </div>
        <div v-else-if="!folder.path" class="card bp-state">
          <span class="bp-dot"><Icon name="disk" :size="20" /></span>
          <div class="bp-text"><b>No backup folder</b></div>
          <button class="btn small primary" @click="changeFolder">Choose a Folder</button>
        </div>
        <div v-else class="card bp-state" :class="state.state">
          <span class="bp-dot"><Icon :name="ICONS[state.state] || 'archive'" :size="20" /></span>
          <div class="bp-text"><b>{{ state.title }}</b><small v-if="state.text">{{ state.text }}</small></div>
        </div>

        <div class="card bp-facts">
          <div><span>Last</span><b>{{ saved.length ? at(saved[0].created) : '–' }}</b></div>
          <div><span>Next</span><b>{{ next ? dayTime(next, nowTick) : '–' }}</b></div>
          <div><span>Free</span><b>{{ folder.path && !folder.problem ? fileSize(folder.free) : '–' }}</b></div>
        </div>

        <template v-if="runs.length">
          <div class="bp-title">Recent</div>
          <div class="card bp-runs">
            <div v-for="(r, i) in runs" :key="`${r.at}-${runs.length - i}`" class="bp-run" :class="r.state">
              <Icon v-if="ICONS[r.state]" :name="ICONS[r.state]" :size="15" /><i v-else class="bp-dash"></i>
              <span class="bp-at">{{ at(r.at) }}</span>
              <span class="bp-kind">{{ ENDS[r.state] || KINDS[r.kind] }}</span>
              <span class="bp-what">{{ runText(r) }}</span>
            </div>
          </div>
        </template>
      </template>

      <template v-else>
        <div class="card bp-to">
          <Icon name="disk" :size="18" />
          <div class="bp-text">
            <b>{{ folder.path || 'No backup folder' }}</b>
            <small v-if="folder.problem" class="bad">{{ folder.problem }}</small>
            <small v-else-if="folder.path">{{ fileSize(folder.free) }} free{{ folder.sameDisk ? ' · Same disk as projects' : '' }}</small>
          </div>
          <button class="btn small" :class="{ primary: !folder.path }" :disabled="running" @click="changeFolder">{{ folder.path ? 'Change' : 'Choose a Folder' }}</button>
        </div>
        <div class="bp-title">Schedules</div>
        <div class="card">
          <div v-for="s in schedules" :key="s.id" class="bp-to bp-sched" :class="{ paused: !s.on }">
            <Icon name="clock" :size="18" />
            <div class="bp-text"><b>{{ scheduleTitle(s) }}</b><small>{{ scheduleText(s) }}</small></div>
            <label class="switch"><input type="checkbox" :aria-label="scheduleTitle(s)" :checked="s.on" @change="toggleSchedule(s)" /><span></span></label>
            <ActionMenu :items="menu(s)" />
          </div>
          <div v-if="!schedules.length" class="bp-empty bp-none">No schedules</div>
        </div>
      </template>
    </template>
    <NewBackupDialog />
  </div>
</template>

<style scoped>
.bp { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 2px; }
.bp > * { flex: none; }
.bp-empty { padding: 32px 0; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
.bp-title { margin: 6px 0 -4px 4px; font-size: var(--fs-sm); color: var(--c-text-3); }

.bp-text { flex: 1; min-width: 0; }
.bp-text b { display: block; font-size: var(--fs-md); font-weight: 600; overflow-wrap: anywhere; }
.bp-text small { display: block; margin-top: 2px; font-size: var(--fs-sm); color: var(--c-text-3); overflow-wrap: anywhere; white-space: pre-line; font-variant-numeric: tabular-nums; }
.bp-text .bad { color: var(--c-danger-text); }
.bp-to { display: flex; align-items: center; gap: 14px; min-height: 62px; padding: 10px 16px; }
.bp-to > .ico { flex: none; color: var(--c-accent-text); }
.bp-sched + .bp-sched { border-top: 1px solid var(--c-border); }
.bp-sched.paused .bp-text, .bp-sched.paused > .ico { opacity: 0.5; }
.bp-none { padding: 22px 0; }

.bp-state { position: relative; display: flex; align-items: center; gap: 16px; min-height: 84px; padding: 14px 18px; }
.bp-state b { font-size: var(--fs-lg); }
.bp-dot { flex: none; display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; background: var(--c-surface-2); color: var(--c-accent-text); }
.bp-state.done .bp-dot { background: rgba(34, 197, 94, 0.14); color: var(--c-success-text); }
.bp-state.failed { border-color: rgba(239, 68, 68, 0.4); }
.bp-state.failed .bp-dot { background: var(--c-danger-soft); color: var(--c-danger-text); }
.bp-state.failed b { color: var(--c-danger-text); }
.bp-bar { position: absolute; left: 18px; right: 18px; bottom: 0; height: 2px; border-radius: 2px; background: var(--c-surface-2); overflow: hidden; }
.bp-bar i { display: block; height: 100%; background: var(--c-accent); transition: width 0.3s; }

.bp-facts { display: grid; grid-template-columns: repeat(3, 1fr); }
.bp-facts div { padding: 12px 18px; }
.bp-facts div + div { border-left: 1px solid var(--c-border); }
.bp-facts span { display: block; font-size: var(--fs-xs); color: var(--c-text-3); }
.bp-facts b { display: block; margin-top: 3px; font-size: var(--fs-md); font-weight: 600; font-variant-numeric: tabular-nums; }

.bp-runs { padding: 2px 16px; }
.bp-run { display: grid; grid-template-columns: 16px 130px 74px minmax(0, 1fr); align-items: center; gap: 12px; min-height: 40px; padding: 6px 0; font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.bp-run + .bp-run { border-top: 1px solid var(--c-border); }
.bp-at { color: var(--c-text); }
.bp-kind { color: var(--c-text-3); }
.bp-what { overflow-wrap: anywhere; white-space: pre-line; }
.bp-run.done .ico { color: var(--c-success-text); }
.bp-run.failed .ico, .bp-run.failed .bp-what { color: var(--c-danger-text); }
.bp-dash { width: 11px; height: 2px; margin-left: 2px; border-radius: 1px; background: var(--c-text-3); }

.phone .bp { overflow: visible; }
.phone .bp .card { border: none; border-radius: 18px; background: var(--ph-card); }
.phone .bp-tabs { align-self: stretch; }
.phone .bp-tabs button { flex: 1; min-height: 38px; font-size: 14px; }
.phone .bp-facts div { padding: 12px 14px; }
.phone .bp-title { margin-left: 16px; font-size: 13px; }
.phone .bp-text b, .phone .bp-facts b { font-size: 15px; }
.phone .bp-text small { font-size: 13px; }
.phone .bp .btn { min-height: 42px; padding: 0 16px; }
.phone .bp-run { grid-template-columns: 16px minmax(0, 1fr) auto; gap: 2px 12px; padding: 9px 0; font-size: 14px; }
.phone .bp-what { grid-row: 2; grid-column: 2 / 4; font-size: 13px; }
</style>
