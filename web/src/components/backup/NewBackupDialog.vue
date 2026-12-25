<script setup>
// Choice of what to back up: YAML and data per project, and single folders of the data.
import { computed, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { backupsOf, chosen, creating, picks, projects, sizes, startBackup } from './useBackups'
import { timeAgo } from '../docker/useDocker'
import { chosenParts, included, sizeOf, stopNote, toggleData, togglePart, usableParts } from '../../lib/backup'
import { fileSize } from '../../lib/files'

const expanded = ref('') // dir of the project whose parts are shown
watch(() => creating.open, () => { expanded.value = '' })

const rows = computed(() => projects.value.map((p) => {
  const pick = picks[p.dir]
  const parts = chosenParts(p, pick)
  const bytes = sizeOf(parts.length ? parts : usableParts(p).filter((x) => !x.optional), sizes[p.dir])
  const last = backupsOf(p.dir)[0]
  return {
    p,
    pick,
    count: parts.length,
    all: usableParts(p).length,
    size: !usableParts(p).length ? 'No data' : bytes === null ? '…' : fileSize(bytes),
    last: last ? timeAgo(last.created) : 'Never',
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
  <BaseModal :open="creating.open" title="New Backup" :width="680" form :error="creating.error" @close="creating.open = false" @submit="startBackup">
    <div class="nb">
      <div class="nb-row nb-head">
        <span>Project</span>
        <label><input type="checkbox" :checked="configs > 0 && configs === rows.length" :indeterminate="configs > 0 && configs < rows.length" @change="allConfig" />YAML + .env</label>
        <label><input type="checkbox" :checked="datas > 0 && datas === withData" :indeterminate="datas > 0 && datas < withData" :disabled="!withData" @change="allData" />Data</label>
        <span class="nb-last">Last backup</span>
        <span></span>
      </div>
      <template v-for="r in rows" :key="r.p.dir">
        <div class="nb-row">
          <span class="nb-name">{{ r.p.name }}</span>
          <label><input v-model="r.pick.config" type="checkbox" :aria-label="`YAML and .env of ${r.p.name}`" /><span class="nb-label">YAML + .env</span></label>
          <label :class="{ off: !r.all }">
            <input type="checkbox" :aria-label="`Data of ${r.p.name}`" :checked="r.pick.data" :indeterminate="r.pick.data && r.count < r.all" :disabled="!r.all" @change="picks[r.p.dir] = toggleData(r.p, r.pick)" />
            <span class="nb-label">Data</span><span class="nb-size">{{ r.size }}</span>
          </label>
          <span class="nb-last">{{ r.last }}</span>
          <button type="button" class="icon-btn nb-more" :class="{ open: expanded === r.p.dir }" :disabled="!r.p.parts.length" :aria-label="`Folders of ${r.p.name}`" @click="expanded = expanded === r.p.dir ? '' : r.p.dir"><Icon name="chevron" :size="15" /></button>
        </div>
        <div v-if="expanded === r.p.dir" class="nb-parts">
          <label v-for="part in r.p.parts" :key="part.id" :class="{ off: part.problem }">
            <input type="checkbox" :checked="r.pick.data && included(part, r.pick)" :disabled="!!part.problem" @change="picks[r.p.dir] = togglePart(r.p, r.pick, part)" />
            <Icon :name="part.kind === 'volume' ? 'database' : part.kind === 'files' ? 'file' : 'folder'" :size="14" />
            <span class="nb-part">{{ part.label }}</span>
            <span class="nb-size">{{ partSize(r.p, part) }}</span>
          </label>
        </div>
      </template>
      <div v-if="!rows.length" class="nb-empty">No projects found.</div>
    </div>
    <p class="nb-note">{{ stopNote(chosen) }}</p>

    <template #footer>
      <button type="button" class="btn" @click="creating.open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: creating.busy }" :disabled="!chosen.length || creating.busy">Back Up</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.nb { max-height: min(420px, 48vh); overflow-y: auto; margin: 0 -8px; padding: 0 8px; }
.nb input { width: auto; flex: none; accent-color: var(--c-accent); }
.nb-row { display: grid; grid-template-columns: minmax(0, 1fr) 112px 128px 110px 28px; align-items: center; gap: 12px; min-height: 40px; font-size: var(--fs-md); }
.nb-row + .nb-row, .nb-parts + .nb-row { border-top: 1px solid var(--c-border); }
.nb-row label { display: flex; align-items: center; gap: 9px; align-self: stretch; cursor: pointer; }
.nb-head { min-height: 32px; font-size: var(--fs-xs); color: var(--c-text-3); }
.nb-row:not(.nb-head) .nb-label { display: none; }
.nb-name { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.nb-size { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
.nb-row:not(.nb-head) .nb-last { font-size: var(--fs-sm); color: var(--c-text-3); white-space: nowrap; }
.nb label.off { cursor: default; }
.nb label.off, .nb label.off .nb-size { color: var(--c-text-3); }
.nb-more .ico { transform: rotate(-90deg); transition: transform 0.15s ease; }
.nb-more.open .ico { transform: none; }
.nb-more:disabled { visibility: hidden; }
.nb-parts { padding: 0 4px 8px 16px; }
.nb-parts label { display: flex; align-items: center; gap: 9px; min-height: 30px; font-size: var(--fs-sm); cursor: pointer; }
.nb-parts .ico { color: var(--c-text-3); }
.nb-part { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.nb-empty { padding: 32px 0; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
.nb-note { min-height: 2.9em; margin: 12px 0 0; font-size: var(--fs-sm); line-height: 1.45; color: var(--c-text-2); }

.phone .nb-head { display: none; }
.phone .nb-head + .nb-row { border-top: none; }
.phone .nb-row { grid-template-columns: auto minmax(0, 1fr) 42px; gap: 0 18px; padding: 8px 0 4px; font-size: 15px; }
.phone .nb-name { grid-column: 1 / 3; }
.phone .nb-last { display: none; }
.phone .nb-more { grid-row: 1; grid-column: 3; width: 42px; height: 36px; }
.phone .nb-row label { grid-row: 2; min-height: 44px; font-size: 14px; }
.phone .nb-row:not(.nb-head) .nb-label { display: inline; }
.phone .nb input { width: 19px; height: 19px; }
.phone .nb-parts label { min-height: 44px; font-size: 14px; }
.phone .nb-note { font-size: 13px; }
</style>
