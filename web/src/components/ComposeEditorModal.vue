<script setup>
import { reactive, ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import FolderPickerModal from './FolderPickerModal.vue'

const props = defineProps({
  open: Boolean,
  isNew: Boolean,
  defaultRoot: { type: String, default: '/docker' },
  initialDir: { type: String, default: '' },
  initialFilename: { type: String, default: 'docker-compose.yaml' },
})

const emit = defineEmits(['close', 'saved'])

const form = reactive({
  name: '',
  dir: '',
  filename: 'docker-compose.yaml',
  content: '',
})

const loading = ref(false)
const errorMsg = ref('')
const showFolderPicker = ref(false)
const showSaveChoices = ref(false)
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

function submitWithMode(mode) {
  showSaveChoices.value = false
  emit('saved', {
    dir: form.dir.trim(),
    filename: form.filename,
    content: form.content,
    mode,
  })
}

watch(() => props.open, (val) => {
  if (!val) return
  errorMsg.value = ''
  showSaveChoices.value = false
  dirManuallyEdited.value = false
  if (props.isNew) {
    form.name = ''
    form.dir = props.defaultRoot
    form.filename = 'docker-compose.yaml'
    form.content = `services:\n  app:\n    image: \n    container_name: \n    restart: unless-stopped\n    ports:\n      - "8080:80"\n`
  } else {
    loadExisting()
  }
})
</script>

<template>
  <div v-if="open" class="ce-backdrop" @click.self="emit('close')">
    <div class="ce-card">
      <header class="ce-head">
        <h3>{{ isNew ? 'New Compose' : `Edit YAML · ${form.name}` }}</h3>
        <button class="close-x" @click="emit('close')">×</button>
      </header>

      <div class="ce-meta">
        <div class="field" v-if="isNew">
          <label>Name</label>
          <input v-model="form.name" class="text-in" placeholder="auto from yaml" @input="onNameInput" />
        </div>
        <div class="field grow">
          <label>Save Directory</label>
          <div class="row">
            <input
              v-model="form.dir"
              class="text-in"
              :readonly="!isNew"
              @input="dirManuallyEdited = true"
            />
            <button v-if="isNew" type="button" class="btn" @click="showFolderPicker = true">Browse</button>
          </div>
        </div>
        <div class="field file-sel">
          <label>File</label>
          <select v-model="form.filename" class="text-in" :disabled="!isNew">
            <option value="docker-compose.yaml">docker-compose.yaml</option>
            <option value="compose.yaml">compose.yaml</option>
          </select>
        </div>
      </div>

      <textarea
        v-model="form.content"
        class="yaml-editor"
        spellcheck="false"
        :disabled="loading"
        @input="onYamlInput"
        @keydown.tab.prevent="handleTab"
      ></textarea>

      <p v-if="errorMsg" class="msg-err">{{ errorMsg }}</p>

      <div class="ce-actions">
        <button class="btn" @click="emit('close')">Cancel</button>
        <div class="spacer"></div>
        <button class="btn primary" :disabled="!form.dir.trim() || !form.content.trim()" @click="showSaveChoices = true">
          Save...
        </button>
      </div>
    </div>

    <!-- Save Mode Prompt -->
    <div v-if="showSaveChoices" class="choice-backdrop" @click.self="showSaveChoices = false">
      <div class="choice-card">
        <h4>Save & Next Step</h4>
        <p>Choose how to apply <code>{{ form.dir }}/{{ form.filename }}</code>:</p>
        <div class="choice-btns">
          <button class="btn" @click="submitWithMode('save')">Save Only</button>
          <button class="btn primary" @click="submitWithMode('up')">Start (up -d)</button>
          <button class="btn build" @click="submitWithMode('build')">Build & Start (--build)</button>
        </div>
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
.ce-backdrop {
  position: fixed;
  inset: 0;
  z-index: 75;
  background: rgba(0, 0, 0, 0.6);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.ce-card {
  width: min(820px, 95vw);
  height: min(600px, 88vh);
  background: rgba(18, 23, 36, 0.97);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 20px;
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  color: #f3f6fc;
}
.ce-head { display: flex; justify-content: space-between; align-items: center; }
.ce-head h3 { font-size: 15px; }
.close-x { background: none; border: none; color: #fff; font-size: 22px; cursor: pointer; line-height: 1; }
.ce-meta { display: flex; gap: 10px; align-items: flex-end; flex-wrap: wrap; }
.field { display: flex; flex-direction: column; gap: 4px; }
.field.grow { flex: 1; min-width: 220px; }
.field.file-sel { width: 175px; }
.field label { font-size: 11px; color: rgba(255, 255, 255, 0.62); }
.row { display: flex; gap: 6px; }
.text-in {
  width: 100%;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 12px;
  outline: none;
}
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
.msg-err { color: #fca5a5; font-size: 12px; }
.btn {
  padding: 8px 14px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.btn.primary { background: #3b82f6; border-color: #60a5fa; }
.btn.build { background: rgba(16, 185, 129, 0.25); border-color: rgba(52, 211, 153, 0.5); color: #a7f3d0; }
.btn:disabled { opacity: 0.4; cursor: default; }

.choice-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
}
.choice-card {
  width: min(440px, 92vw);
  background: rgba(22, 28, 42, 0.98);
  border: 1px solid rgba(255, 255, 255, 0.18);
  border-radius: 16px;
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.choice-card h4 { font-size: 15px; }
.choice-card p { font-size: 12px; color: rgba(255, 255, 255, 0.72); }
.choice-card code { background: rgba(255, 255, 255, 0.1); padding: 2px 6px; border-radius: 6px; }
.choice-btns { display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; }
</style>
