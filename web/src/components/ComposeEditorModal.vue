<script setup>
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { yamlVariables, serializeEnv, newEntry, suggestedValue, isSecretKey } from '../lib/envfile'
import CodeArea from './CodeArea.vue'
import Icon from './Icon.vue'
import { apiFetch } from '../lib/api'
import { domainUrl } from '../lib/appUrl'
import { confirmYaml } from '../lib/composeCheck'
import { confirmDialog } from '../lib/confirm'
import { useEscape } from '../lib/escape'
import { isPhone } from '../lib/phone'
import FolderPickerModal from './FolderPickerModal.vue'

const props = defineProps({
  open: Boolean,
  isNew: Boolean,
  defaultRoot: { type: String, default: '/docker' },
  initialDir: { type: String, default: '' },
  initialFilename: { type: String, default: 'docker-compose.yaml' },
})

const emit = defineEmits(['close', 'saved', 'open-existing'])

// New projects: the variables the YAML uses can be filled in on the ".env" pane and are
// written next to the compose file on save, so the first start already has them.
const pane = ref('yaml') // yaml | env
const envVals = reactive({})
const revealed = ref(new Set())
// Re-read the variables only once typing pauses, so the count does not flicker
// through half-typed names ($G, $GR, …).
const varsSource = ref('')
let varsTimer = 0
function showPane(name) {
  if (name === 'env') {
    clearTimeout(varsTimer)
    varsSource.value = form.content
  }
  pane.value = name
}
const vars = computed(() => [...yamlVariables(varsSource.value)]) // [name, default]
const envNeeded = computed(() => vars.value.filter(([k, d]) => !d && !envVals[k]).length)

function envContent() {
  return serializeEnv(vars.value.filter(([k]) => envVals[k]).map(([k]) => newEntry(k, envVals[k])))
}
function onEnvFocus(e, k, def) {
  if (envVals[k] || def) return
  const v = suggestedValue(k)
  if (!v) return
  envVals[k] = v
  nextTick(() => e.target.select())
}
function toggleReveal(k) {
  const s = new Set(revealed.value)
  if (s.has(k)) s.delete(k)
  else s.add(k)
  revealed.value = s
}

const form = reactive({
  name: '',
  dir: '',
  filename: 'docker-compose.yaml',
  content: '',
})

const loading = ref(false)

// Must come after `form`: a watcher created earlier cannot track form.content.
watch(() => form.content, (v) => {
  clearTimeout(varsTimer)
  varsTimer = setTimeout(() => { varsSource.value = v }, 500)
})
// YAML as last loaded / created, to detect unsaved edits.
const original = ref('')
const errorMsg = ref('')
const showFolderPicker = ref(false)
const dirManuallyEdited = ref(false)
const nameTyped = ref(false) // by hand: the YAML no longer suggests one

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
  if (!props.isNew || dirManuallyEdited.value || nameTyped.value) return
  const guessed = inferServiceName(form.content)
  if (guessed) {
    form.name = guessed
    form.dir = `${props.defaultRoot.replace(/\/+$/, '')}/${guessed}`
  }
}

function onNameInput() {
  nameTyped.value = !!form.name.trim()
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

// New projects: warn when Location already holds a compose file, so saving does not
// silently replace one written over SSH.
const existing = ref(null) // { dir, filename }
let existTimer = 0
let existSeq = 0
watch(() => [props.open, form.dir], ([open, d]) => {
  clearTimeout(existTimer)
  existing.value = null
  const dir = (d || '').trim().replace(/\/+$/, '')
  if (!open || !props.isNew || !dir || dir === props.defaultRoot.replace(/\/+$/, '')) return
  const seq = ++existSeq
  existTimer = setTimeout(async () => {
    try {
      const data = await apiFetch(`/api/docker/compose/file?dir=${encodeURIComponent(dir)}`)
      if (seq === existSeq) existing.value = { dir: data.dir, filename: data.filename }
    } catch { /* no compose file there */ }
  }, 400)
})

// A compose file with a `build:` key needs --build; users don't have to know that.
function hasBuildSection(yamlText) {
  return /^\s+build\s*:/m.test(yamlText)
}

// After Save & Start, create home apps for services that publish a web port.
const addToHome = ref(true)
const domain = ref('') // optional: the address it will have behind the reverse proxy
const builtInWindow = ref(false)
const pinned = ref(false)

const yamlRef = ref(null)
const checking = ref('') // '' | 'save' | 'start'

async function submit(start) {
  if (checking.value) return
  const home = start && props.isNew && addToHome.value ? { url: domainUrl(domain.value), builtInWindow: builtInWindow.value, pinned: pinned.value } : null
  errorMsg.value = home?.url === null ? 'This is not a domain: ' + domain.value.trim() : ''
  if (errorMsg.value) return
  if (existing.value && existing.value.dir === form.dir.trim().replace(/\/+$/, '') && !(await confirmDialog({
    title: 'Replace the existing compose file?',
    message: `${existing.value.dir}/${existing.value.filename} will be overwritten.`,
    confirmText: 'Replace',
    danger: true,
  }))) return
  clearTimeout(varsTimer)
  varsSource.value = form.content
  const env = props.isNew ? envContent() : ''
  const { content } = form
  checking.value = start ? 'start' : 'save'
  const valid = await confirmYaml({
    dir: form.dir.trim(), content, env, editor: yamlRef.value?.el,
    reveal: () => { pane.value = 'yaml'; return nextTick() },
    note: start ? 'It would be saved and then fail to start.' : '',
  })
  checking.value = ''
  if (!valid || !props.open) return
  const mode = !start ? 'save' : hasBuildSection(form.content) ? 'build' : 'up'
  emit('saved', {
    dir: form.dir.trim(),
    filename: form.filename,
    content,
    mode,
    env,
    home,
  })
}

async function closeWithEsc() {
  const changed = form.content !== original.value || Object.values(envVals).some(Boolean)
  if (changed && !(await confirmDialog({
    title: 'Discard changes?',
    message: 'Your edits have not been saved.',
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
  nameTyped.value = false
  pane.value = 'yaml'
  domain.value = ''
  builtInWindow.value = false
  pinned.value = false
  varsSource.value = ''
  for (const k of Object.keys(envVals)) delete envVals[k]
  revealed.value = new Set()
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

      <div v-if="isNew" class="ce-seg">
        <button :class="{ on: pane === 'yaml' }" @click="showPane('yaml')">compose.yaml</button>
        <button :class="{ on: pane === 'env' }" @click="showPane('env')">.env<span class="ce-count" :class="{ none: !envNeeded }">{{ envNeeded || '' }}</span></button>
      </div>

      <CodeArea
        v-show="pane === 'yaml'"
        ref="yamlRef"
        v-model="form.content"
        class="yaml-editor"
        yaml
        :disabled="loading"
        @input="onYamlInput"
        @keydown.tab.prevent="handleTab"
      />

      <div v-if="isNew" v-show="pane === 'env'" class="ce-env">
        <template v-if="vars.length">
          <div class="ce-env-row ce-env-head"><span>Name</span><span>Value</span></div>
          <div v-for="[k, def] in vars" :key="k" class="ce-env-row">
            <span class="ce-env-key">{{ k }}</span>
            <div class="ce-env-val" :class="{ secret: isSecretKey(k) }">
              <input
                v-model="envVals[k]"
                class="text-in"
                :class="{ masked: isSecretKey(k) && !revealed.has(k) }"
                :placeholder="def ? `Default: ${def}` : 'Not set'"
                spellcheck="false"
                autocomplete="off"
                @focus="onEnvFocus($event, k, def)"
              />
              <button v-if="isSecretKey(k)" type="button" class="ce-eye" tabindex="-1" @click="toggleReveal(k)">
                <Icon :name="revealed.has(k) ? 'eye-off' : 'eye'" :size="14" />
              </button>
            </div>
          </div>
        </template>
        <p v-else class="ce-env-empty">This compose file doesn't use any variables.</p>
      </div>
      <p v-if="errorMsg" class="msg-err">{{ errorMsg }}</p>

      <div v-if="isNew" class="ce-home">
        <label class="check">
          <input v-model="addToHome" type="checkbox" />
          <span>Add web services to Home</span>
        </label>
        <input v-model="domain" class="text-in" placeholder="Domain (optional)" :disabled="!addToHome" autocomplete="off" autocapitalize="off" spellcheck="false" />
        <label v-if="!isPhone" class="check" :class="{ off: !addToHome }">
          <input v-model="builtInWindow" type="checkbox" :disabled="!addToHome" />
          <span>Open in built-in window</span>
        </label>
        <label v-if="!isPhone" class="check" :class="{ off: !addToHome }">
          <input v-model="pinned" type="checkbox" :disabled="!addToHome" />
          <span>Pin to Dock</span>
        </label>
      </div>

      <div class="ce-actions">
        <button class="btn" @click="emit('close')">Cancel</button>
        <div class="spacer"></div>
        <span v-if="existing" class="ce-exists">
          Folder already has {{ existing.filename }} ·
          <button type="button" class="ce-link" @click="emit('open-existing', existing.dir)">Open it</button>
        </span>
        <button class="btn" :class="{ busy: checking === 'save' }" :disabled="!!checking || loading || !form.dir.trim() || !form.content.trim()" @click="submit(false)">Save</button>
        <button class="btn primary" :class="{ busy: checking === 'start' }" :disabled="!!checking || loading || !form.dir.trim() || !form.content.trim()" @click="submit(true)">Save &amp; Start</button>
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
.ce-home { display: flex; align-items: center; gap: 16px; font-size: var(--fs-sm); color: var(--c-text-2); }
.ce-home .check { flex: none; }
.ce-home .check.off { opacity: 0.5; }
.ce-home .text-in { flex: 1; min-width: 0; }
.ce-exists { margin-right: 6px; font-size: var(--fs-sm); color: var(--c-warn-text); white-space: nowrap; }
.ce-link { padding: 0; border: 0; background: none; color: var(--c-accent-text); font: inherit; cursor: pointer; }
.ce-link:hover { text-decoration: underline; }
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
.ce-seg { display: inline-flex; gap: 2px; padding: 3px; border-radius: var(--r-md); background: rgba(255, 255, 255, 0.06); align-self: flex-start; margin-bottom: -4px; }
.ce-seg button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 12px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--c-text-2);
  font-size: 12px;
  cursor: pointer;
}
.ce-seg button.on { background: rgba(255, 255, 255, 0.14); color: #fff; }
.ce-count {
  min-width: 18px;
  height: 16px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--c-accent-soft);
  color: var(--c-accent-text);
  font-size: 10.5px;
  line-height: 16px;
  text-align: center;
}
/* The slot stays when nothing is missing, so the button never changes width. */
.ce-count.none { background: transparent; }
.ce-env {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 0;
  border-radius: 12px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.03);
}
.ce-env-row {
  display: grid;
  grid-template-columns: minmax(140px, 1fr) minmax(200px, 1.8fr);
  align-items: center;
  gap: 10px;
  padding: 5px 14px;
}
.ce-env-head { font-size: 11px; color: var(--c-text-3); padding-bottom: 2px; }
.ce-env-key {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ce-env-val { position: relative; display: flex; }
.ce-env-val .text-in {
  flex: 1;
  min-width: 0;
  height: 30px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.ce-env-val.secret .text-in { padding-right: 32px; }
.ce-env-val .masked { -webkit-text-security: disc; text-security: disc; }
.ce-eye {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--c-text-3);
  cursor: pointer;
}
.ce-eye:hover { color: var(--c-text); background: rgba(148, 163, 184, 0.14); }
.ce-env-empty { height: 100%; display: grid; place-items: center; margin: 0; font-size: 13px; color: var(--c-text-3); }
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
  white-space: pre-wrap;
}
.ce-actions { display: flex; align-items: center; gap: 8px; }
.spacer { flex: 1; }
.msg-err { color: var(--c-danger-text); font-size: 12px; }
.phone .ce-actions { flex-wrap: wrap; }
.phone .ce-home { flex-wrap: wrap; gap: 8px; }
.phone .ce-home .text-in { flex: 1 0 100%; }
.phone .ce-exists { order: -1; flex: 1 0 100%; margin: 0; }
</style>
