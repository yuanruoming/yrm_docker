<script setup>
// Running uploads and server jobs (copy, move, compress, extract), above the footer.
import { computed } from 'vue'
import Icon from '../Icon.vue'
import { fileSize, jobLabel } from '../../lib/files'
import { cancelJob, jobs } from './jobs'
import { cancelAllUploads, cancelUpload, retryUpload, uploads } from './uploads'

const MAX_ROWS = 50 // a dropped folder can hold thousands of files
const shown = computed(() => uploads.slice(0, MAX_ROWS))

const percent = (done, total) => (total ? Math.min(100, Math.floor((done / total) * 100)) : 0)
const withSpeed = (p, speed) => `${p}%${speed >= 1 ? ` · ${fileSize(speed)}/s` : ''}`

function status(u) {
  if (u.state === 'queued') return 'Waiting'
  if (u.state === 'waiting') return 'Reconnecting…'
  if (u.state === 'error') return u.error
  return withSpeed(percent(u.sent, u.size), u.speed)
}

function jobStatus(j) {
  if (j.canceling) return 'Canceling…'
  if (!j.total) return 'Preparing…'
  return withSpeed(percent(j.done, j.total), j.speed)
}
</script>

<template>
  <div v-if="uploads.length || jobs.length" class="up">
    <div v-for="j in jobs" :key="j.id" class="up-row">
      <span class="up-name">{{ jobLabel(j) }}</span>
      <span class="up-size">{{ j.total ? fileSize(j.total) : '' }}</span>
      <span class="up-bar"><i :style="{ width: `${percent(j.done, j.total)}%` }"></i></span>
      <span class="up-status">{{ jobStatus(j) }}</span>
      <span class="up-btns"><button class="icon-btn" :disabled="j.canceling" @click="cancelJob(j)"><Icon name="x" :size="14" /></button></span>
    </div>
    <div v-for="u in shown" :key="u.key" class="up-row">
      <span class="up-name">{{ u.name }}</span>
      <span class="up-size">{{ fileSize(u.size) }}</span>
      <span class="up-bar" :class="u.state"><i :style="{ width: `${percent(u.sent, u.size)}%` }"></i></span>
      <span class="up-status" :class="{ bad: u.state === 'error' }">{{ status(u) }}</span>
      <span class="up-btns">
        <button v-if="u.state === 'error'" class="icon-btn" @click="retryUpload(u)"><Icon name="restart" :size="13" /></button>
        <button class="icon-btn" @click="cancelUpload(u)"><Icon name="x" :size="14" /></button>
      </span>
    </div>
    <div v-if="uploads.length > 1" class="up-all">
      <span>{{ uploads.length }} uploads</span>
      <button @click="cancelAllUploads">Cancel All</button>
    </div>
  </div>
</template>

<style scoped>
.up {
  flex: none;
  max-height: 132px;
  overflow-y: auto;
  border: 1px solid var(--c-border);
  border-radius: var(--r-lg);
  background: var(--c-surface);
  padding: 6px 8px 6px 14px;
}
.up-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px 150px 170px 58px;
  align-items: center;
  gap: 12px;
  height: 30px;
  font-size: var(--fs-sm);
}
.up-name, .up-status { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.up-size { color: var(--c-text-3); text-align: right; font-variant-numeric: tabular-nums; }
.up-status { color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.up-status.bad { color: var(--c-danger-text); }
.up-bar { height: 6px; border-radius: 99px; background: rgba(255, 255, 255, 0.08); overflow: hidden; }
.up-bar i { display: block; height: 100%; border-radius: 99px; background: var(--c-accent); }
.up-bar.waiting i { background: var(--c-warn); }
.up-bar.error i { background: var(--c-danger); }
.up-btns { display: flex; justify-content: flex-end; }
.up-all { position: sticky; bottom: -6px; display: flex; justify-content: space-between; margin: 0 -8px -6px -14px; padding: 5px 16px 7px 14px; background: #1b2233; font-size: 12px; color: var(--c-text-3); }
.up-all button { border: none; background: none; color: var(--c-accent-text); font: inherit; cursor: pointer; }
</style>
