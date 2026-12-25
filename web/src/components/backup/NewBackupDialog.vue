<script setup>
// Choice of what to back up: projects with their data, and single folders of the data.
import { computed, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { candidates, chosen, creating, picks, saveSchedule, sizes, startBackup } from './useBackups'
import { chosenParts, included, sizeOf, TIMES, toggleData, togglePart, toggleProject, usableParts, WEEK } from '../../lib/backup'
import { fileSize, plural } from '../../lib/files'

const expanded = ref('') // dir of the project whose parts are shown
const query = ref('')
const only = ref(false) // the selected ones
watch(() => creating.open, (on) => {
  if (!on) return
  expanded.value = ''
  query.value = ''
  only.value = !!creating.schedule
})
const scheduled = computed(() => creating.mode === 'schedule')

const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  return candidates.value.filter((p) => p.name.toLowerCase().includes(q) && (!only.value || picks[p.dir].on))
})
const rows = computed(() => shown.value.map((p) => {
  const pick = picks[p.dir]
  const parts = chosenParts(p, pick)
  const bytes = sizeOf(parts.length ? parts : usableParts(p).filter((x) => !x.optional), sizes[p.dir])
  return {
    p,
    pick,
    count: parts.length,
    all: usableParts(p).length,
    size: p.deleted ? 'Deleted' : !usableParts(p).length ? 'No data' : bytes === null ? '…' : fileSize(bytes),
  }
}))

// The boxes in the head are for the rows that are shown.
const count = (key) => rows.value.filter((r) => r.pick[key]).length
const ons = computed(() => count('on'))
const datas = computed(() => count('data'))
const withData = computed(() => rows.value.filter((r) => r.all).length)

function allProjects() {
  const on = ons.value < rows.value.length
  for (const r of rows.value) if (r.pick.on !== on) picks[r.p.dir] = toggleProject(r.p, r.pick)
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
  <BaseModal :open="creating.open" :title="creating.schedule ? 'Edit Schedule' : 'New Backup'" :width="680" form :error="creating.error" @close="creating.open = false" @submit="scheduled ? saveSchedule() : startBackup()">
    <div class="nb-find">
      <input v-model="query" class="text-in" placeholder="Search…" spellcheck="false" autocomplete="off" @keydown.enter.prevent />
      <div class="seg">
        <button type="button" :class="{ on: !only }" @click="only = false">All</button>
        <button type="button" :class="{ on: only }" @click="only = true">Selected<small v-if="chosen.length">{{ chosen.length }}</small></button>
      </div>
    </div>
    <div class="nb">
      <div class="nb-row nb-head">
        <label><input type="checkbox" :checked="ons > 0 && ons === rows.length" :indeterminate="ons > 0 && ons < rows.length" :disabled="!rows.length" @change="allProjects" />Project</label>
        <label><input type="checkbox" :checked="datas > 0 && datas === withData" :indeterminate="datas > 0 && datas < withData" :disabled="!withData" @change="allData" />Data</label>
        <span></span>
      </div>
      <template v-for="r in rows" :key="r.p.dir">
        <div class="nb-row">
          <label><input type="checkbox" :aria-label="r.p.name" :checked="r.pick.on" @change="picks[r.p.dir] = toggleProject(r.p, r.pick)" /><span class="nb-name">{{ r.p.name }}</span></label>
          <label :class="{ off: !r.all }">
            <input type="checkbox" :aria-label="`Data of ${r.p.name}`" :checked="r.pick.data" :indeterminate="r.pick.data && r.count < r.all" :disabled="!r.all" @change="picks[r.p.dir] = toggleData(r.p, r.pick)" />
            <span class="nb-label">Data</span><span class="nb-size">{{ r.size }}</span>
          </label>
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
      <div v-if="!rows.length" class="nb-empty">{{ only && !query ? 'Nothing selected' : 'No projects found' }}</div>
    </div>

    <div class="nb-when">
      <div v-if="!creating.schedule" class="seg">
        <button type="button" :class="{ on: !scheduled }" @click="creating.mode = 'once'">Once</button>
        <button type="button" :class="{ on: scheduled }" @click="creating.mode = 'schedule'">Schedule</button>
      </div>
      <template v-if="scheduled">
        <select v-model="creating.when.every" class="text-in" aria-label="How often">
          <option value="day">Every day</option>
          <option value="week">Every week</option>
        </select>
        <select v-if="creating.when.every === 'week'" v-model="creating.when.day" class="text-in" aria-label="Day">
          <option v-for="d in WEEK" :key="d.day" :value="d.day">{{ d.name }}</option>
        </select>
        <select v-model="creating.when.time" class="text-in" aria-label="Time">
          <option v-for="t in TIMES" :key="t">{{ t }}</option>
        </select>
        <label>Keep last<input v-model.number="creating.when.keep" class="text-in" type="number" min="1" max="99" required /></label>
      </template>
    </div>

    <template #footer>
      <button type="button" class="btn" @click="creating.open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: creating.busy }" :disabled="!chosen.length || creating.busy">{{ scheduled ? 'Save Schedule' : chosen.length ? `Back Up ${plural(chosen.length, 'Project')}` : 'Back Up' }}</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.nb-find { display: flex; align-items: center; gap: 10px; }
.nb-find .text-in { flex: 1; min-width: 0; }
.nb-find .seg { align-self: center; }
.nb-find .seg button { font-size: var(--fs-xs); white-space: nowrap; }
.nb-find small { margin-left: 5px; font-size: 10px; color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.nb-when { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; min-height: 46px; padding-top: 10px; border-top: 1px solid var(--c-border); font-size: var(--fs-sm); color: var(--c-text-2); }
.nb-when .seg { align-self: center; margin-right: 4px; }
.nb-when .text-in { width: auto; padding: 6px 9px; font-size: var(--fs-sm); }
.nb-when label { display: flex; align-items: center; gap: 8px; margin-left: 4px; }
.nb-when input { width: 62px; }
/* Always as tall, so searching does not move the buttons. */
.nb { height: min(340px, 40vh); overflow-y: auto; margin: 0 -8px; padding: 0 8px; }
.nb input { width: auto; flex: none; accent-color: var(--c-accent); }
.nb-row { display: grid; grid-template-columns: minmax(0, 1fr) 150px 28px; align-items: center; gap: 12px; min-height: 40px; font-size: var(--fs-md); }
.nb-row + .nb-row, .nb-parts + .nb-row { border-top: 1px solid var(--c-border); }
.nb-row label { display: flex; align-items: center; gap: 9px; align-self: stretch; cursor: pointer; }
.nb-head { min-height: 32px; font-size: var(--fs-xs); color: var(--c-text-3); }
.nb-row:not(.nb-head) .nb-label { display: none; }
.nb-name { font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.nb-size { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; white-space: nowrap; }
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

.phone .nb-head { display: none; }
.phone .nb-head + .nb-row { border-top: none; }
.phone .nb-row { grid-template-columns: minmax(0, 1fr) 130px 42px; gap: 0 10px; min-height: 52px; font-size: 15px; }
.phone .nb-more { width: 42px; height: 42px; }
.phone .nb-row:not(.nb-head) .nb-label { display: inline; }
.phone .nb input { width: 19px; height: 19px; }
.phone .nb-find .seg button { font-size: 13px; }
/* Room for all choices, so switching does not move the buttons. */
.phone .nb-when { min-height: 154px; align-content: flex-start; }
.phone .nb-when .seg { flex: 1 0 100%; margin: 0; }
.phone .nb-when .seg button { flex: 1; min-height: 36px; font-size: 14px; }
.phone .nb-when .text-in { min-height: 42px; font-size: 16px; }
.phone .nb-parts label { min-height: 44px; font-size: 14px; }
</style>
