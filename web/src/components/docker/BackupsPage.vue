<script setup>
// Docker › Backup, for the window and the phone.
import { computed, onMounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import {
  canceling, cancelBackup, changeFolder, deleteBackup, downloadUrl, folder, itemOf, loadBackups, loaded, loadError,
  picks, projects, ready, running, saved, sizes, startBackup,
} from './useBackups'
import { timeAgo } from './useDocker'
import { chosenParts, contentsOf, included, lastBackup, sizeOf, stateText, toggleData, togglePart, usableParts } from '../../lib/backup'
import { fileSize, fileTime, plural } from '../../lib/files'
import { isPhone } from '../../lib/phone'

const props = defineProps({ active: Boolean })
onMounted(loadBackups)
watch(() => props.active, (on) => { if (on) loadBackups() })

const expanded = ref('') // dir of the project whose parts are shown

const rows = computed(() => projects.value.map((p) => {
  const pick = picks[p.dir]
  const parts = chosenParts(p, pick)
  const last = lastBackup(p, saved.value)
  const bytes = sizeOf(parts.length ? parts : usableParts(p).filter((x) => !x.optional), sizes[p.dir])
  return {
    p,
    pick,
    count: parts.length,
    all: usableParts(p).length,
    size: !usableParts(p).length ? 'No data' : bytes === null ? '…' : fileSize(bytes),
    last: last.data ? timeAgo(last.data) : last.any ? `YAML only · ${timeAgo(last.any)}` : 'Never',
    item: itemOf(p),
  }
}))

const configs = computed(() => rows.value.filter((r) => r.pick.config).length)
const datas = computed(() => rows.value.filter((r) => r.pick.data).length)
const withData = computed(() => rows.value.filter((r) => r.all).length)

function allConfig() {
  const on = configs.value < rows.value.length
  for (const r of rows.value) r.pick.config = on
}
function allData() {
  const on = datas.value < withData.value
  for (const r of rows.value) if (r.all && r.pick.data !== on) picks[r.p.dir] = toggleData(r.p, r.pick)
}

const partSize = (p, part) => {
  const n = sizes[p.dir]?.[part.id]
  return part.problem ? part.problem : n === undefined ? '…' : n < 0 ? 'Unknown' : fileSize(n)
}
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
          <small v-else-if="folder.path && folder.sameDisk" class="warn">{{ fileSize(folder.free) }} free · Same disk as the projects: if it breaks, both are gone</small>
          <small v-else-if="folder.path">{{ fileSize(folder.free) }} free</small>
          <small v-else>Best on another disk than the projects.</small>
        </div>
        <button class="btn" :class="{ primary: !folder.path }" :disabled="running" @click="changeFolder">{{ folder.path ? 'Change' : 'Choose a Folder' }}</button>
      </div>

      <div class="card bp-table">
        <div class="bp-row bp-head">
          <span>Project</span>
          <label><input type="checkbox" :checked="configs > 0 && configs === rows.length" :indeterminate="configs > 0 && configs < rows.length" :disabled="running" @change="allConfig" />YAML + .env</label>
          <label><input type="checkbox" :checked="datas > 0 && datas === withData" :indeterminate="datas > 0 && datas < withData" :disabled="running || !withData" @change="allData" />Data</label>
          <span class="bp-last">Last backup</span>
          <span></span>
        </div>
        <template v-for="r in rows" :key="r.p.dir">
          <div class="bp-row">
            <span class="bp-name">{{ r.p.name }}</span>
            <label class="bp-config"><input v-model="r.pick.config" type="checkbox" :disabled="running" /><span class="bp-label">YAML + .env</span></label>
            <label :class="{ off: !r.all }">
              <input type="checkbox" :checked="r.pick.data" :indeterminate="r.pick.data && r.count < r.all" :disabled="running || !r.all" @change="picks[r.p.dir] = toggleData(r.p, r.pick)" />
              <span class="bp-label">Data</span><span class="bp-size">{{ r.size }}</span>
            </label>
            <span class="bp-last" :class="r.item?.state">{{ r.item ? stateText(r.item) : r.last }}</span>
            <button class="icon-btn bp-more" :class="{ open: expanded === r.p.dir }" :disabled="!r.p.parts.length" :aria-label="`Data of ${r.p.name}`" @click="expanded = expanded === r.p.dir ? '' : r.p.dir"><Icon name="chevron" :size="15" /></button>
          </div>
          <div v-if="expanded === r.p.dir" class="bp-parts">
            <label v-for="part in r.p.parts" :key="part.id" :class="{ off: part.problem }">
              <input type="checkbox" :checked="r.pick.data && included(part, r.pick)" :disabled="running || !!part.problem" @change="picks[r.p.dir] = togglePart(r.p, r.pick, part)" />
              <Icon :name="part.kind === 'volume' ? 'database' : part.kind === 'files' ? 'file' : 'folder'" :size="14" />
              <span class="bp-part">{{ part.label }}</span>
              <span class="bp-size">{{ partSize(r.p, part) }}</span>
            </label>
          </div>
        </template>
        <div v-if="!rows.length" class="bp-empty">No projects found.</div>
      </div>

      <template v-if="isPhone">
        <button v-if="running" class="btn bp-go" :class="{ busy: canceling }" @click="cancelBackup">Cancel</button>
        <button v-else class="btn primary bp-go" :disabled="!ready" @click="startBackup">Back Up</button>
      </template>

      <template v-if="folder.path && !folder.problem">
        <div class="bp-title">{{ saved.length ? plural(saved.length, 'backup') : 'No backups in this folder yet' }}</div>
        <div v-if="saved.length" class="card bp-list">
          <div v-for="b in saved" :key="b.path" class="bp-item">
            <div class="bp-item-text">
              <b>{{ b.project }}</b>
              <small>{{ contentsOf(b) }}</small>
            </div>
            <span class="bp-date">{{ fileTime(b.created * 1000) }}</span>
            <span class="bp-size">{{ fileSize(b.size) }}</span>
            <a class="icon-btn" :href="downloadUrl(b)" download :aria-label="`Download ${b.project}`"><Icon name="pull" :size="15" /></a>
            <button class="icon-btn" :aria-label="`Delete ${b.project}`" @click="deleteBackup(b)"><Icon name="trash" :size="15" /></button>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped>
.bp { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; padding-right: 2px; container-type: inline-size; }
.bp > * { flex: none; }
.bp-empty { padding: 40px 0; text-align: center; font-size: 13px; color: var(--c-text-3); }
.bp input { width: auto; flex: none; accent-color: var(--c-accent); }

.bp-to { display: flex; align-items: center; gap: 14px; padding: 13px 16px; }
.bp-to .ico { color: var(--c-accent-text); }
.bp-to-text { flex: 1; min-width: 0; }
.bp-to-text b { display: block; font-size: var(--fs-md); font-weight: 600; overflow-wrap: anywhere; }
.bp-to-text small { display: block; margin-top: 2px; font-size: var(--fs-sm); color: var(--c-text-3); }
.bp-to-text .bad { color: var(--c-danger-text); }
.bp-to-text .warn { color: var(--c-warn-text); }

.bp-table { padding: 4px 0; }
.bp-row { display: grid; grid-template-columns: minmax(120px, 1.4fr) 120px minmax(130px, 0.8fr) minmax(130px, 1fr) 28px; align-items: center; gap: 14px; min-height: 42px; padding: 0 12px 0 16px; font-size: var(--fs-md); }
.bp-row + .bp-row, .bp-parts + .bp-row { border-top: 1px solid var(--c-border); }
.bp-row label { display: flex; align-items: center; gap: 9px; align-self: stretch; cursor: pointer; }
.bp-head { min-height: 34px; font-size: var(--fs-xs); color: var(--c-text-3); }
.bp-row:not(.bp-head) .bp-label { display: none; }
.bp-name { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bp-size { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.bp-last { font-size: var(--fs-sm); color: var(--c-text-3); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; font-variant-numeric: tabular-nums; }
.bp-head .bp-last { font-size: inherit; }
.bp-last.preparing, .bp-last.stopping, .bp-last.packing, .bp-last.starting, .bp-last.saving { color: var(--c-accent-text); }
.bp-last.done { color: var(--c-success-text); }
.bp-last.failed { color: var(--c-danger-text); }
.bp label.off { cursor: default; }
.bp label.off, .bp label.off .bp-size { color: var(--c-text-3); }
.bp-more .ico { transform: rotate(-90deg); transition: transform 0.15s ease; }
.bp-more.open .ico { transform: none; }
.bp-more:disabled { visibility: hidden; }

.bp-parts { padding: 2px 16px 10px 32px; }
.bp-parts label { display: flex; align-items: center; gap: 9px; min-height: 30px; font-size: var(--fs-sm); cursor: pointer; }
.bp-parts .ico { color: var(--c-text-3); }
.bp-part { flex: 1; min-width: 0; overflow-wrap: anywhere; }

.bp-title { margin: 6px 0 -4px 4px; font-size: var(--fs-sm); color: var(--c-text-3); }
.bp-item { display: flex; align-items: center; gap: 14px; min-height: 50px; padding: 6px 10px 6px 16px; }
.bp-item + .bp-item { border-top: 1px solid var(--c-border); }
.bp-item-text { flex: 1; min-width: 0; }
.bp-item-text b { display: block; font-size: var(--fs-md); font-weight: 500; }
.bp-item-text small { display: block; margin-top: 1px; font-size: var(--fs-xs); color: var(--c-text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bp-date { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.bp-item .bp-size { width: 74px; text-align: right; }
.bp-item .icon-btn + .icon-btn { margin-left: -10px; }

.phone .bp { overflow: visible; }
.phone .bp .card { border: none; border-radius: 18px; background: var(--ph-card); }
.phone .bp-to { flex-wrap: wrap; }
.phone .bp-to .btn, .phone .bp-go { flex: 1 0 100%; min-height: 46px; font-size: 14.5px; }
.phone .bp-to-text b { font-size: 15px; }
.phone .bp-to-text small { font-size: 13px; }
.phone .bp-head { display: none; }
.phone .bp-row { grid-template-columns: auto minmax(0, 1fr) 42px; gap: 0 18px; padding: 10px 8px 6px 16px; font-size: 15px; }
.phone .bp-head + .bp-row { border-top: none; }
.phone .bp-name { grid-column: 1 / 3; }
.phone .bp-last { grid-row: 2; grid-column: 1 / 3; font-size: 13px; }
.phone .bp-more { grid-row: 1 / 3; grid-column: 3; width: 42px; height: 42px; }
.phone .bp-row label { grid-row: 3; min-height: 44px; font-size: 14px; }
.phone .bp-row:not(.bp-head) .bp-label { display: inline; }
.phone .bp input { width: 19px; height: 19px; }
.phone .bp-parts label { min-height: 44px; font-size: 14px; }
.phone .bp-item { flex-wrap: wrap; gap: 0 10px; padding: 10px 8px 10px 16px; }
.phone .bp-item-text { flex: 1 0 calc(100% - 20px); }
.phone .bp-item-text b { font-size: 15px; }
.phone .bp-item-text small { font-size: 13px; white-space: normal; }
.phone .bp-date { flex: 1; }
.phone .bp-item .bp-size { width: auto; }
.phone .bp-item .icon-btn { width: 42px; height: 42px; }
</style>
