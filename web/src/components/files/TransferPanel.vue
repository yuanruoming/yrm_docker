<script setup>
// Card in the bottom right corner with running uploads and server jobs (copy, move,
// compress, extract). It stays when the Files window is closed.
import { computed, ref } from 'vue'
import Icon from '../Icon.vue'
import { fileSize, jobLabel } from '../../lib/files'
import { cancelJob, jobs } from './jobs'
import { batch, cancelAllUploads, cancelUpload, retryUpload, uploads } from './uploads'

const MAX_ROWS = 50 // a dropped folder can hold thousands of files
const collapsed = ref(false)

const percent = (done, total) => (total ? Math.min(100, Math.floor((done / total) * 100)) : 0)
const withSpeed = (p, speed) => `${p}%${speed >= 1 ? ` · ${fileSize(speed)}/s` : ''}`

const list = computed(() => [
  ...jobs.map((j) => ({
    key: j.id,
    name: jobLabel(j),
    percent: percent(j.done, j.total),
    status: j.canceling ? 'Canceling…' : j.total ? withSpeed(percent(j.done, j.total), j.speed) : 'Preparing…',
    state: '',
    size: j.total,
    busy: j.canceling,
    cancel: () => cancelJob(j),
  })),
  ...uploads.slice(0, MAX_ROWS).map((u) => ({
    key: u.key,
    name: u.name,
    percent: percent(u.sent, u.size),
    status: { queued: 'Waiting', waiting: 'Reconnecting…', error: u.error }[u.state] || withSpeed(percent(u.sent, u.size), u.speed),
    state: u.state,
    size: u.size,
    retry: u.state === 'error' ? () => retryUpload(u) : null,
    cancel: () => cancelUpload(u),
  })),
])

const title = computed(() => {
  const active = uploads.filter((u) => u.state !== 'error').length
  if (jobs.length && uploads.length) return `${jobs.length + uploads.length} transfers`
  if (jobs.length) return jobs.length > 1 ? `${jobs.length} transfers` : collapsed.value ? jobLabel(jobs[0]) : 'Transfer'
  if (!active) return 'Upload failed'
  return batch.total > 1 ? `Uploading ${Math.min(batch.done + 1, batch.total)} of ${batch.total}` : 'Uploading'
})
const current = computed(() => list.value.find((i) => i.state !== 'error' && i.state !== 'queued') || list.value[0])
</script>

<template>
  <Transition name="tp">
    <section v-if="list.length" class="tp">
      <header class="tp-head" @click="collapsed = !collapsed">
        <span class="tp-title">{{ title }}</span>
        <span v-if="collapsed" class="tp-percent">{{ current.percent }}%</span>
        <button v-if="uploads.length > 1 && !collapsed" class="tp-all" @click.stop="cancelAllUploads">Cancel All</button>
        <button class="icon-btn" :class="{ up: collapsed }"><Icon name="chevron" :size="15" /></button>
      </header>
      <span v-if="collapsed" class="tp-bar flat" :class="current.state"><i :style="{ width: `${current.percent}%` }"></i></span>
      <div v-else class="tp-list">
        <div v-for="i in list" :key="i.key" class="tp-row">
          <div class="tp-main">
            <div class="tp-line"><span class="tp-name">{{ i.name }}</span><span class="tp-dim">{{ i.size ? fileSize(i.size) : '' }}</span></div>
            <span class="tp-bar" :class="i.state"><i :style="{ width: `${i.percent}%` }"></i></span>
            <span class="tp-status" :class="{ bad: i.state === 'error' }">{{ i.status }}</span>
          </div>
          <button v-if="i.retry" class="icon-btn" @click="i.retry"><Icon name="restart" :size="13" /></button>
          <button class="icon-btn tp-x" :disabled="i.busy" @click="i.cancel"><Icon name="x" :size="14" /></button>
        </div>
      </div>
    </section>
  </Transition>
</template>

<style scoped>
/* Above the windows (also maximized ones), below every dialog. */
.tp {
  position: fixed;
  right: 18px;
  bottom: var(--float-bottom);
  z-index: 67;
  width: min(340px, calc(100vw - 36px));
  border: 1px solid var(--c-border-strong);
  border-radius: var(--r-lg);
  background: var(--c-dialog);
  box-shadow: var(--shadow-dialog);
  color: var(--c-text);
  overflow: hidden;
}
.tp-head { display: flex; align-items: center; gap: 8px; height: 42px; padding: 0 8px 0 14px; cursor: pointer; }
.tp-title { flex: 1; min-width: 0; font-size: var(--fs-md); font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tp-percent { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.tp-all { border: none; background: none; color: var(--c-accent-text); font-size: var(--fs-sm); cursor: pointer; }
.tp-head .up { transform: rotate(180deg); }
.tp-list { max-height: 250px; overflow-y: auto; border-top: 1px solid var(--c-border); padding: 4px 0; }
.tp-row { display: flex; align-items: center; gap: 2px; padding: 8px 8px 8px 14px; }
.tp-main { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 5px; margin-right: 6px; }
.tp-line { display: flex; gap: 10px; font-size: var(--fs-sm); }
.tp-name { flex: 1; }
.tp-name, .tp-status { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tp-dim, .tp-status { color: var(--c-text-3); font-size: 12px; font-variant-numeric: tabular-nums; }
.tp-status.bad { color: var(--c-danger-text); white-space: normal; }
.tp-bar { display: block; height: 5px; border-radius: 99px; background: rgba(255, 255, 255, 0.08); overflow: hidden; }
.tp-bar.flat { height: 3px; border-radius: 0; }
.tp-bar i { display: block; height: 100%; border-radius: inherit; background: var(--c-accent); }
.tp-bar.waiting i { background: var(--c-warn); }
.tp-bar.error i { background: var(--c-danger); }
.tp-enter-active, .tp-leave-active { transition: opacity 0.18s ease, transform 0.18s ease; }
.tp-enter-from, .tp-leave-to { opacity: 0; transform: translateY(12px); }
.phone .tp { left: 14px; right: 14px; width: auto; }
</style>
