<script setup>
// Docker › Compose › Import: pick a backup from the backup folder, look at it, bring it back.
import { computed, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import Icon from '../Icon.vue'
import { canceling, cancelBackup, changeFolder, dataParts, folder, importing, importRunning, job, loaded, loadError, pickBackup, running, saved, startImport } from './useBackups'
import { importRows, jobProgress, stateText } from '../../lib/backup'
import { fileSize, fileTime } from '../../lib/files'

const rows = computed(() => importRows(saved.value, folder.value.path, importing.folder, importing.query))
const progress = computed(() => jobProgress(job.value.items))
const plan = computed(() => importing.plan)
const problems = computed(() => plan.value.parts.filter((p) => p.problem))
const outside = computed(() => plan.value.parts.filter((p) => p.optional && !p.problem))
const ready = computed(() => plan.value && !plan.value.self && (importing.config || (importing.data && dataParts(plan.value).length) || importing.extra.length))

const step = computed(() => {
  if (importRunning.value) return 'running'
  if (importing.backup) return 'confirm'
  if (!loaded.value) return 'loading'
  return folder.value.path && !folder.value.problem ? 'list' : 'folder'
})
const verb = computed(() => (plan.value?.exists ? 'Replace' : 'Import'))

// The words stay while the dialog fades out.
const title = ref('Import')
watch([step, plan, () => importing.open], () => {
  if (!importing.open) return
  if (step.value === 'running') title.value = `Importing ${job.value.items[0].name}`
  else if (step.value === 'confirm') title.value = `${verb.value} ${plan.value?.project || importing.backup.project}`
  else title.value = 'Import'
}, { immediate: true })
</script>

<template>
  <BaseModal :open="importing.open" :title="title" :width="560" :form="step === 'confirm'" :error="step === 'confirm' ? importing.error : null" @close="importing.open = false" @submit="startImport">
    <div v-if="step === 'running'" class="im-run">
      <span>{{ stateText(progress.item) }}</span>
      <div class="im-bar"><i :style="{ width: `${progress.part * 100}%` }"></i></div>
    </div>

    <template v-else-if="step === 'confirm'">
      <p class="im-date">Backup from {{ fileTime(importing.backup.created * 1000) }} · {{ fileSize(importing.backup.size) }}</p>
      <div v-if="!plan" class="im-empty">{{ importing.error ? '' : 'Loading…' }}</div>
      <div v-else class="im-parts">
        <component :is="plan.exists ? 'label' : 'div'" class="im-part" :class="{ off: !plan.config }">
          <input v-if="plan.exists" v-model="importing.config" type="checkbox" :disabled="!plan.config || plan.self" /><Icon name="file" :size="14" /><span>YAML + .env</span><small v-if="!plan.config">Not in this backup</small>
        </component>
        <component :is="plan.exists ? 'label' : 'div'" v-if="dataParts(plan).length" class="im-part">
          <input v-if="plan.exists" v-model="importing.data" type="checkbox" :disabled="plan.self" /><Icon name="database" :size="14" /><span>Data<small>{{ dataParts(plan).map((p) => p.label).join(', ') }}</small></span>
        </component>
        <label v-for="p in outside" :key="p.id" class="im-part"><input v-model="importing.extra" type="checkbox" :value="p.id" :disabled="plan.self" /><Icon name="folder" :size="14" /><span>{{ p.label }}</span></label>
        <div v-for="p in problems" :key="p.id" class="im-part off"><Icon name="x" :size="14" /><span>{{ p.label }}<small>{{ p.problem }}</small></span></div>
        <p v-if="plan.self" class="im-self">YRM Docker cannot replace its own data while it is running.</p>
        <label v-else-if="plan.exists" class="im-part im-keep"><input v-model="importing.keep" type="checkbox" /><span>Keep a copy of the current data</span></label>
      </div>
    </template>

    <template v-else-if="step === 'list'">
      <div class="im-path">
        <button class="icon-btn" :disabled="!importing.folder" aria-label="Back to the folders" @click="importing.folder = ''"><Icon name="back" :size="16" /></button>
        <span>{{ folder.path }}{{ importing.folder ? `/${importing.folder}` : '' }}</span>
      </div>
      <input v-if="!importing.folder" v-model="importing.query" class="text-in" placeholder="Search…" spellcheck="false" autocomplete="off" />
      <div class="im-list" :class="{ files: importing.folder }">
        <button v-for="r in rows" :key="r.name" class="im-row" @click="r.folder ? (importing.folder = r.name) : pickBackup(r.backup)">
          <Icon :name="r.folder ? 'folder' : 'archive'" :size="16" /><span>{{ r.name }}</span><small v-if="r.backup">{{ fileSize(r.backup.size) }}</small>
        </button>
        <div v-if="!rows.length" class="im-empty">{{ importing.query ? 'Nothing found' : 'No backups in this folder' }}</div>
      </div>
    </template>

    <div v-else class="im-empty">
      <template v-if="step === 'loading'">{{ loadError || 'Loading…' }}</template>
      <template v-else>
        <p>{{ folder.problem || 'No backup folder' }}</p>
        <button class="btn primary" @click="changeFolder">Choose a Folder</button>
      </template>
    </div>

    <template #footer>
      <button v-if="step === 'running'" type="button" class="btn" :class="{ busy: canceling }" :disabled="canceling" @click="cancelBackup">Cancel</button>
      <template v-else-if="step === 'confirm'">
        <button type="button" class="btn" @click="importing.backup = null">Back</button>
        <button type="submit" class="btn" :class="[plan?.exists ? 'danger' : 'primary', { busy: importing.busy }]" :disabled="!ready || running || importing.busy">{{ verb }}</button>
      </template>
      <button v-else type="button" class="btn" @click="importing.open = false">Cancel</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.im-empty { min-height: 120px; padding: 40px 0; text-align: center; font-size: var(--fs-md); color: var(--c-text-3); }
.im-empty p { margin-bottom: 14px; }
.im-path { display: flex; align-items: center; gap: 8px; font-size: var(--fs-sm); color: var(--c-text-2); }
.im-path span { min-width: 0; overflow-wrap: anywhere; }
.im-path .icon-btn { flex: none; }
/* Without the search field the list is as much taller, so the dialog keeps its size. */
.im-list { height: min(300px, 42vh); margin: 0 -8px; overflow-y: auto; }
.im-list.files { height: calc(min(300px, 42vh) + 47px); }
.im-row { display: flex; align-items: center; gap: 12px; width: 100%; min-height: 40px; padding: 7px 8px; border: none; border-radius: var(--r-md); background: none; color: var(--c-text); font: inherit; font-size: var(--fs-md); text-align: left; cursor: pointer; }
.im-row:hover { background: var(--c-hover); }
.im-row .ico { flex: none; color: var(--c-accent-text); }
.im-row span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.im-row small { flex: none; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }

.im-date { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.im-parts { max-height: min(320px, 42vh); overflow-y: auto; }
.im-part { display: flex; align-items: center; gap: 9px; min-height: 36px; padding: 4px 0; font-size: var(--fs-md); }
label.im-part { cursor: pointer; }
.im-part input { width: auto; flex: none; accent-color: var(--c-accent); }
.im-part .ico { flex: none; color: var(--c-text-3); }
.im-part span { min-width: 0; overflow-wrap: anywhere; }
.im-part small { margin-left: 9px; font-size: var(--fs-sm); color: var(--c-text-3); }
.im-part.off { color: var(--c-text-3); cursor: default; }
.im-self { margin-top: 10px; font-size: var(--fs-sm); color: var(--c-text-2); }

.im-run { padding: 26px 0 20px; font-size: var(--fs-md); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.im-bar { height: 4px; margin-top: 12px; border-radius: 2px; background: var(--c-surface-2); overflow: hidden; }
.im-bar i { display: block; height: 100%; background: var(--c-accent); transition: width 0.3s; }

.phone .im-row { min-height: 48px; font-size: 15px; }
.phone .im-part { min-height: 44px; font-size: 15px; }
.phone .im-part input { width: 19px; height: 19px; }
.phone .im-path .icon-btn { width: 42px; height: 42px; }
</style>
