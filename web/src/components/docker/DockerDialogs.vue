<script setup>
// Every dialog of the Docker window in one place. They live outside the window
// (teleported / fixed), so they also keep working when it is hidden.
import { computed } from 'vue'
import ImportDialog from '../backup/ImportDialog.vue'
import BaseModal from '../BaseModal.vue'
import ComposeEditorModal from '../ComposeEditorModal.vue'
import TaskProgressModal from '../TaskProgressModal.vue'
import {
  netDialog, createNetwork, pullDialog, pullImage,
  cleanup, cleanupTotal, runCleanup, disk, DISK_KINDS, formatBytes,
  servicePick, closeServicePick, editor, handleComposeSaved, defaultComposeRoot, openExistingProject,
  task, hideTask, deleteDialog, deleteProject,
} from './useDocker'

function closeEditor() {
  editor.open = false
}

const PICK_TEXT = {
  domain: { title: 'Which service uses this domain?', none: 'No Domain', use: 'Use Domain' },
  name: { title: 'Which service gets this name?', none: 'No Name', use: 'Use Name' },
  port: { title: 'Which port is the web page?', none: 'Cancel', use: 'Add to Home' },
}
const pickText = computed(() => PICK_TEXT[servicePick.kind])
</script>

<template>
  <ImportDialog />

  <!-- New Network -->
  <BaseModal :open="netDialog.open" title="New Network" form :error="netDialog.error" @close="netDialog.open = false" @submit="createNetwork">
    <label class="field">
      <span>Name</span>
      <input v-model="netDialog.name" class="text-in" placeholder="my-network" autofocus required />
    </label>
    <div class="nf-row">
      <label class="field">
        <span>Subnet <em>(optional)</em></span>
        <input v-model="netDialog.subnet" class="text-in" placeholder="172.30.0.0/16" />
      </label>
      <label class="field">
        <span>Gateway <em>(optional)</em></span>
        <input v-model="netDialog.gateway" class="text-in" placeholder="172.30.0.1" :disabled="!netDialog.subnet" />
      </label>
    </div>
    <label class="check">
      <input v-model="netDialog.internal" type="checkbox" />
      <span>Isolated (no internet access)</span>
    </label>
    <template #footer>
      <button type="button" class="btn" @click="netDialog.open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: netDialog.busy }" :disabled="netDialog.busy || !netDialog.name.trim()">Create</button>
    </template>
  </BaseModal>

  <!-- Pull Image -->
  <BaseModal :open="pullDialog.open" title="Pull Image" form :error="pullDialog.error" @close="pullDialog.open = false" @submit="pullImage">
    <label class="field">
      <span>Image</span>
      <input v-model="pullDialog.ref" class="text-in" placeholder="nginx:latest or ghcr.io/user/app:latest" autofocus required />
    </label>
    <template #footer>
      <button type="button" class="btn" @click="pullDialog.open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: pullDialog.busy }" :disabled="pullDialog.busy">Pull</button>
    </template>
  </BaseModal>

  <!-- Clean Up Disk -->
  <BaseModal :open="cleanup.open" title="Clean Up Disk" :width="460" form @close="cleanup.open = false" @submit="runCleanup">
    <p class="form-hint">Running containers and the images, volumes and cache they use are never touched.</p>
    <div class="cu-list">
      <label v-for="k in DISK_KINDS" :key="k.key" class="cu-row" :class="{ risky: k.risky }">
        <input v-model="cleanup.sel[k.prune]" type="checkbox" />
        <div class="cu-meta">
          <div class="cu-name">{{ k.pruneLabel }}</div>
          <div class="cu-hint">{{ k.hint }}</div>
        </div>
        <span class="cu-size">{{ disk ? formatBytes(disk[k.key].reclaimable) : '…' }}</span>
      </label>
    </div>
    <template #footer>
      <span class="cu-total">Frees up to <b>{{ formatBytes(cleanupTotal) }}</b></span>
      <button type="button" class="btn" @click="cleanup.open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: cleanup.busy }" :disabled="cleanup.busy || !Object.values(cleanup.sel).some(Boolean)">Clean Up</button>
    </template>
  </BaseModal>

  <!-- Which service, or which port -->
  <BaseModal :open="servicePick.open" :title="pickText.title" :width="460" form @close="closeServicePick('')" @submit="closeServicePick(servicePick.choice)">
    <p class="form-hint dp-url">{{ servicePick.value }}</p>
    <div class="cu-list dp-list">
      <label v-for="c in servicePick.options" :key="c.name" class="cu-row">
        <input v-model="servicePick.choice" type="radio" name="picked-service" :value="c.name" />
        <span class="cu-meta cu-name">{{ c.label }}</span>
        <span v-if="c.port" class="cu-size">Port {{ c.port }}</span>
      </label>
    </div>
    <template #footer>
      <button type="button" class="btn" @click="closeServicePick('')">{{ pickText.none }}</button>
      <button type="submit" class="btn primary">{{ pickText.use }}</button>
    </template>
  </BaseModal>

  <!-- Delete Project -->
  <BaseModal :open="deleteDialog.open" :title="`Delete project “${deleteDialog.project?.name || ''}”?`" :width="460" form @close="deleteDialog.open = false" @submit="deleteProject">
    <p class="form-hint del-text">Containers and networks will be removed, and the project folder will be deleted:</p>
    <code class="del-path">{{ deleteDialog.project?.dir }}</code>
    <p class="form-hint del-warn">Everything inside this folder, including data the containers stored there, is deleted. This cannot be undone.</p>
    <p v-if="deleteDialog.apps.length" class="form-hint del-text">Also removed from Home: {{ deleteDialog.apps.map((a) => a.name).join(', ') }}</p>
    <label class="check">
      <input v-model="deleteDialog.volumes" type="checkbox" />
      <span>Also delete named volumes</span>
    </label>
    <template #footer>
      <button type="button" class="btn" @click="deleteDialog.open = false">Cancel</button>
      <button type="submit" class="btn danger-solid">Delete</button>
    </template>
  </BaseModal>

  <ComposeEditorModal
    :open="editor.open"
    :isNew="editor.isNew"
    :defaultRoot="defaultComposeRoot"
    :initialDir="editor.dir"
    @close="closeEditor"
    @saved="handleComposeSaved"
    @open-existing="openExistingProject"
  />
  <TaskProgressModal :task="task" @close="hideTask" />
</template>

<style scoped>
.del-text { margin: 0; }
.del-path {
  display: block;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: rgba(255, 255, 255, 0.06);
  font-size: 12.5px;
  word-break: break-all;
}
.del-warn { margin: 0; color: var(--c-warn-text, #fcd34d); }
.nf-row { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
.cu-list { display: flex; flex-direction: column; border: 1px solid var(--c-border); border-radius: var(--r-md); overflow: hidden; }
.dp-url { overflow-wrap: anywhere; }
.dp-list { flex: none; }
.cu-row { display: flex; align-items: center; gap: 12px; padding: 11px 14px; cursor: pointer; }
.cu-row + .cu-row { border-top: 1px solid var(--c-border); }
.cu-row:hover { background: var(--c-hover); }
.cu-row input { accent-color: var(--c-accent); }
.cu-meta { flex: 1; min-width: 0; }
.cu-name { font-size: var(--fs-md); }
.cu-hint { font-size: 11.5px; color: var(--c-text-3); }
.cu-row.risky .cu-hint { color: var(--c-warn-text); }
.cu-size { font-size: var(--fs-sm); color: var(--c-text-2); font-variant-numeric: tabular-nums; }
.cu-total { margin-right: auto; align-self: center; font-size: var(--fs-sm); color: var(--c-text-3); }
.cu-total b { color: var(--c-text); }
</style>
