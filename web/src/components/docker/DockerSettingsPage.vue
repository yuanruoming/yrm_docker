<script setup>
import { ref } from 'vue'
import BaseModal from '../BaseModal.vue'
import { defaultComposeRoot, dockerHostInput, stackRoots, saveDockerSettings, showRootPicker } from './useDocker'

// Read-only rows; values change only through Change, so a stray keystroke cannot
// point the panel at a Docker address that does not answer.
const hostDialog = ref(false)
const hostDraft = ref('')
const saving = ref(false)

function changeHost() {
  hostDraft.value = dockerHostInput.value
  hostDialog.value = true
}

async function saveHost() {
  saving.value = true
  const ok = await saveDockerSettings({ host: hostDraft.value.trim() })
  saving.value = false
  if (ok) hostDialog.value = false
}
</script>

<template>
  <div class="settings-page">
    <div class="panel ds-list">
      <div class="ds-row">
        <div class="ds-text">
          <h4>Docker Source</h4>
          <p>{{ dockerHostInput }}</p>
        </div>
        <button class="btn small" @click="changeHost">Change</button>
      </div>
      <div class="ds-row">
        <div class="ds-text">
          <h4>Default Compose Directory</h4>
          <p>{{ defaultComposeRoot }}</p>
          <p class="ds-sub">Mounted stack roots: {{ stackRoots.join(', ') }}</p>
        </div>
        <button class="btn small" @click="showRootPicker = true">Change</button>
      </div>
    </div>

    <BaseModal :open="hostDialog" title="Docker Source" :width="460" form @close="hostDialog = false" @submit="saveHost">
      <label class="field">
        <span>Address</span>
        <input v-model="hostDraft" class="text-in" placeholder="unix:///var/run/docker.sock" autocomplete="off" spellcheck="false" required />
      </label>
      <p class="form-hint">The new address is tried before it is saved.</p>
      <template #footer>
        <button type="button" class="btn" @click="hostDialog = false">Cancel</button>
        <button type="submit" class="btn primary" :disabled="saving">{{ saving ? 'Connecting…' : 'Save' }}</button>
      </template>
    </BaseModal>
  </div>
</template>

<style scoped>
.dk .ds-list { padding: 0; }
.ds-row { display: flex; align-items: center; gap: 16px; padding: 14px 18px; }
.ds-row + .ds-row { border-top: 1px solid var(--c-border); }
.ds-text { flex: 1; min-width: 0; }
.ds-text h4 { font-size: 13.5px; font-weight: 600; margin-bottom: 3px; }
.ds-text p { font-size: 12.5px; color: var(--c-text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ds-text .ds-sub { color: var(--c-text-3); font-size: 12px; margin-top: 2px; }
</style>
