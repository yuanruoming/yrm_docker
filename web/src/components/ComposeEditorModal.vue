<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { yamlVariables } from '../lib/envfile'
import { apiFetch } from '../lib/api'
import { confirmDialog } from '../lib/confirm'
import { useEscape } from '../lib/escape'
import FolderPickerModal from './FolderPickerModal.vue'

const props = defineProps({
  open: Boolean,
  isNew: Boolean,
  defaultRoot: { type: String, default: '/docker' },
  initialDir: { type: String, default: '' },
  initialFilename: { type: String, default: 'docker-compose.yaml' },
})

const emit = defineEmits(['close', 'saved'])

// Variables the YAML needs that have no default (a new project has no .env yet).
const unsetVars = computed(() => [...yamlVariables(form.content)].filter(([, d]) => !d).map(([k]) => k))

const form = reactive({
  name: '',
  dir: '',
  filename: 'docker-compose.yaml',
  content: '',
})

const loading = ref(false)
// YAML as last loaded / created, to detect unsaved edits.
const original = ref('')
const errorMsg = ref('')
const showFolderPicker = ref(false)
const dirManuallyEdited = ref(false)

function inferServiceName(yamlText) {
  const lines = yamlText.split(/\r?\n/)
  let inServices = false
  for (const line of lines) {
    if (/^\s*services\s*:/.test(line)) {
      inServices = true
      continue
    }
    if (inServices) {
      if (/^\S/.test(line) && !/^\s*#/.test(line)) break
      const m = line.match(/^\s{2,4}([a-zA-Z0-9_-]+)\s*:/)
      if (m) return m[1].toLowerCase()
    }
  }
  return ''
}

function onYamlInput() {
  if (!props.isNew || dirManuallyEdited.value) return
  const guessed = inferServiceName(form.content)
  if (guessed) {
    form.name = guessed
    form.dir = `${props.defaultRoot.replace(/\/+$/, '')}/${guessed}`
  }
}

function onNameInput() {
  if (!props.isNew || dirManuallyEdited.value) return
  const clean = form.name.trim().toLowerCase().replace(/[^a-z0-9_-]/g, '')
  if (clean) {
    form.dir = `${props.defaultRoot.replace(/\/+$/, '')}/${clean}`
  }
}

function handleTab(ev) {
  const el = ev.target
  const start = el.selectionStart
  const end = el.selectionEnd
  form.content = form.content.slice(0, start) + '  ' + form.content.slice(end)
  requestAnimationFrame(() => {
    el.selectionStart = el.selectionEnd = start + 2
  })
}

async function loadExisting() {
  loading.value = true
  errorMsg.value = ''
  try {
    const data = await apiFetch(`/api/docker/compose/file?dir=${encodeURIComponent(props.initialDir)}`)
    form.dir = data.dir
    form.filename = data.filename || 'docker-compose.yaml'
    form.content = data.content || ''
    original.value = form.content
    form.name = data.dir.split('/').pop() || ''
  } catch (e) {
    errorMsg.value = e.message || 'Failed to read compose file'
  } finally {
    loading.value = false
  }
}

function onFolderPicked(path) {
  dirManuallyEdited.value = true
  form.dir = path
  showFolderPicker.value = false
}

// A compose file with a `build:` key needs --build; users don't have to know that.
function hasBuildSection(yamlText) {
  return /^\s+build\s*:/m.test(yamlText)
}

// After Save & Start, create home apps for services that publish a web port.
const addToHome = ref(true)

function submit(start) {
  const mode = !start ? 'save' : hasBuildSection(form.content) ? 'build' : 'up'
  emit('saved', {
    dir: form.dir.trim(),
    filename: form.filename,
    content: form.content,
    mode,
    addToHome: start && props.isNew && addToHome.value,
  })
}

async function closeWithEsc() {
  if (form.content !== original.value && !(await confirmDialog({
    title: 'Discard changes?',
    message: 'Your edits to the YAML have not been saved.',
    confirmText: 'Discard',
    danger: true,
  }))) return
  emit('close')
}
useEscape(() => props.open, closeWithEsc)

watch(() => props.open, (val) => {
  if (!val) return
  errorMsg.value = ''
  dirManuallyEdited.value = false
  if (props.isNew) {
    form.name = ''
    form.dir = props.defaultRoot
    form.filename = 'docker-compose.yaml'
    form.content = `services:\n  app:\n    image: \n    container_name: \n    restart: unless-stopped\n    ports:\n      - "8080:80"\n`
    original.value = form.content
  } else {
    loadExisting()
  }
})
</script>

<template>
  <div v-if="open" class="ce-backdrop">
    <div class="ce-card">
      <header class="ce-head">
        <h3>{{ isNew ? 'New Compose' : `Edit · ${form.name}` }}</h3>
        <button class="icon-btn" @click="emit('close')">
          <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></svg>
        </button>
      </header>

      <div v-if="isNew" class="ce-meta">
        <div class="field name-field">
          <label>Name</label>
          <input v-model="form.name" class="text-in" placeholder="my-app" @input="onNameInput" />
        </div>
        <div class="field grow">
          <label>Location</label>
          <div class="row">
            <input v-model="form.dir" class="text-in" @input="dirManuallyEdited = true" />
            <button type="button" class="btn" @click="showFolderPicker = true">Browse</button>
          </div>
        </div>
      </div>
      <p v-else class="ce-path">{{ form.dir }}/{{ form.filename }}</p>

      <textarea
        v-model="form.content"
        class="yaml-editor"
        spellcheck="false"
        :disabled="loading"
        @input="onYamlInput"
        @keydown.tab.prevent="handleTab"
      ></textarea>

      <p v-if="isNew" class="ce-vars">
        <template v-if="unsetVars.length">Needs <b>{{ unsetVars.join(', ') }}</b>. Set them in the project's .env tab after saving.</template>
      </p>
      <p v-if="errorMsg" class="msg-err">{{ errorMsg }}</p>

      <div class="ce-actions">
        <button class="btn" @click="emit('close')">Cancel</button>
        <label v-if="isNew" class="check ce-home" title="When it starts, services with a web port get an icon on the home page">
          <input v-model="addToHome" type="checkbox" />
          <span>Add web services to Home</span>
        </label>
        <div class="spacer"></div>
        <button class="btn" :disabled="loading || !form.dir.trim() || !form.content.trim()" @click="submit(false)">Save</button>
        <button class="btn primary" :disabled="loading || !form.dir.trim() || !form.content.trim()" @click="submit(true)">Save &amp; Start</button>
      </div>
    </div>

    <FolderPickerModal
      :open="showFolderPicker"
      :initialPath="defaultRoot"
      @close="showFolderPicker = false"
      @select="onFolderPicked"
    />
  </div>
</template>

<style scoped>
.ce-home { margin-left: 8px; font-size: var(--fs-sm); color: var(--c-text-2); }
.ce-backdrop {
  position: fixed;
  inset: 0;
  z-index: 75;
  background: var(--c-backdrop);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.ce-card {
  width: min(820px, 95vw);
  height: min(600px, 88vh);
  background: var(--c-dialog);
  border: 1px solid var(--c-border-strong);
  border-radius: var(--r-xl);
  box-shadow: var(--shadow-dialog);
  padding: 16px 20px 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  color: var(--c-text);
}
.ce-head { display: flex; justify-content: space-between; align-items: center; }
.ce-head h3 { font-size: var(--fs-lg); font-weight: 600; }
.ce-meta { display: flex; gap: 10px; align-items: flex-end; flex-wrap: wrap; }
.field { display: flex; flex-direction: column; gap: 4px; }
.field.grow { flex: 1; min-width: 220px; }
.field.name-field { width: 200px; }
.ce-vars { min-height: 18px; margin-top: -4px; font-size: 12px; color: var(--c-text-3); }
.ce-vars b { color: var(--c-accent-text); font-weight: 500; }
.ce-path { font-size: 12px; color: rgba(255, 255, 255, 0.5); margin-top: -4px; }
.field label { font-size: 12px; color: var(--c-text-2); }
.row { display: flex; gap: 6px; }
.text-in { padding: 8px 10px; font-size: 12.5px; }
select.text-in option { background: #161d2d; color: #fff; }
.yaml-editor {
  flex: 1;
  min-height: 0;
  width: 100%;
  padding: 14px;
  border-radius: 12px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: #0b0f17;
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  line-height: 1.55;
  resize: none;
  outline: none;
}
.ce-actions { display: flex; align-items: center; gap: 8px; }
.spacer { flex: 1; }
.msg-err { color: var(--c-danger-text); font-size: 12px; }
</style>
