<script setup>
import Icon from '../Icon.vue'
import { fileSize } from '../../lib/files'
import { cancelUpload, retryUpload, uploads } from './uploads'

const percent = (u) => (u.state === 'done' ? 100 : u.size ? Math.floor((u.sent / u.size) * 100) : 0)

function status(u) {
  if (u.state === 'queued') return 'Waiting'
  if (u.state === 'waiting') return 'Reconnecting…'
  if (u.state === 'error') return u.error
  if (u.state === 'done') return 'Done'
  return `${percent(u)}%${u.speed ? ` · ${fileSize(u.speed)}/s` : ''}`
}
</script>

<template>
  <div v-if="uploads.length" class="up">
    <div v-for="u in uploads" :key="u.key" class="up-row">
      <span class="up-name">{{ u.name }}</span>
      <span class="up-size">{{ fileSize(u.size) }}</span>
      <span class="up-bar" :class="u.state"><i :style="{ width: `${percent(u)}%` }"></i></span>
      <span class="up-status" :class="{ bad: u.state === 'error' }">{{ status(u) }}</span>
      <span class="up-btns">
        <button v-if="u.state === 'error'" class="icon-btn" @click="retryUpload(u)"><Icon name="restart" :size="13" /></button>
        <button v-if="u.state !== 'done'" class="icon-btn" @click="cancelUpload(u)"><Icon name="x" :size="14" /></button>
      </span>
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
</style>
