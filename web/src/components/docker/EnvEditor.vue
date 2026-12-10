<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { toast } from '../../lib/toast'
import {
  parseEnv, serializeEnv, newEntry, yamlVariables, yamlUsesEnvFile, suggestedValue,
  COMMON_KEYS, KEY_RE, isSecretKey,
} from '../../lib/envfile'

// The project's .env: a table (or the raw text) with hints taken from the compose file.
// Saving only writes the file; applying it is left to Build (the pending-change badge shows up).
const props = defineProps({
  dir: { type: String, required: true },
  active: Boolean,
})
const emit = defineEmits(['saved'])

const mode = ref('table') // table | text
const loading = ref(false)
const loadError = ref('')
const saving = ref(false)
const exists = ref(false)
const original = ref('') // file content as last loaded / saved
const items = ref([]) // table model (see lib/envfile.js)
const text = ref('') // text model
const yaml = ref('')
const revealed = ref(new Set())
const tableRef = ref(null)

const content = computed(() => (mode.value === 'text' ? text.value : serializeEnv(items.value)))
const dirty = computed(() => !loading.value && !loadError.value && content.value !== original.value)

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    const [env, file] = await Promise.all([
      apiFetch(`/api/docker/compose/env?dir=${encodeURIComponent(props.dir)}`),
      apiFetch(`/api/docker/compose/file?dir=${encodeURIComponent(props.dir)}`).catch(() => ({ content: '' })),
    ])
    exists.value = !!env.exists
    original.value = env.content || ''
    yaml.value = file.content || ''
    reset()
  } catch (e) {
    loadError.value = e.message
  } finally {
    loading.value = false
  }
}

function reset() {
  items.value = parseEnv(original.value)
  text.value = original.value
  revealed.value = new Set()
}

watch(() => [props.active, props.dir], ([on]) => { if (on && !dirty.value) load() }, { immediate: true })

function setMode(m) {
  if (m === mode.value) return
  if (m === 'text') text.value = serializeEnv(items.value)
  else items.value = parseEnv(text.value)
  mode.value = m
}

// ---- hints from the compose file ----
const yamlVars = computed(() => yamlVariables(yaml.value))
const usesEnvFile = computed(() => yamlUsesEnvFile(yaml.value))
const entries = computed(() => items.value.filter((it) => it.kind === 'kv'))
const keys = computed(() => new Set(entries.value.map((it) => it.key.trim())))
const missing = computed(() => [...yamlVars.value.keys()].filter((k) => !keys.value.has(k)))
const suggestions = computed(() => {
  const out = [...missing.value]
  for (const k of COMMON_KEYS) if (!keys.value.has(k) && !out.includes(k)) out.push(k)
  return out
})

function problem(it) {
  const k = it.key.trim()
  if (!k) return ''
  if (!KEY_RE.test(k)) return 'Invalid name'
  if (entries.value.filter((e) => e.key.trim() === k).length > 1) return 'Duplicate'
  return ''
}
function unused(it) {
  const k = it.key.trim()
  return !!k && !usesEnvFile.value && yaml.value !== '' && !yamlVars.value.has(k)
}

// ---- editing ----
async function addRow(key = '', focusValue = false) {
  if (mode.value !== 'table') setMode('table')
  const it = newEntry(key, key ? suggestedValue(key, yamlVars.value.get(key)) : '')
  items.value.push(it)
  await nextTick()
  const row = tableRef.value?.querySelector(`[data-row="${it.id}"]`)
  row?.querySelector(focusValue ? '.env-val' : '.env-key')?.focus()
}

function addMissing() {
  for (const k of missing.value) items.value.push(newEntry(k, suggestedValue(k, yamlVars.value.get(k))))
}

function removeRow(it) {
  items.value = items.value.filter((x) => x !== it)
}

// Picking a suggested name fills its usual value when the value is still empty.
function onKeyChange(it) {
  it.key = it.key.trim()
  if (!it.value && it.key) it.value = suggestedValue(it.key, yamlVars.value.get(it.key))
}

function toggleReveal(it) {
  const s = new Set(revealed.value)
  if (s.has(it.id)) s.delete(it.id)
  else s.add(it.id)
  revealed.value = s
}

async function save() {
  if (saving.value || !dirty.value) return
  if (mode.value === 'table' && entries.value.some((it) => problem(it))) {
    toast.error('Fix the highlighted variable names first.')
    return
  }
  saving.value = true
  try {
    const body = content.value
    await apiFetch('/api/docker/compose/env', { method: 'PUT', body: JSON.stringify({ dir: props.dir, content: body }) })
    original.value = body
    exists.value = true
    if (mode.value === 'table') items.value = parseEnv(body)
    emit('saved')
  } catch (e) {
    toast.error(`Could not save .env: ${e.message}`)
  } finally {
    saving.value = false
  }
}

async function revert() {
  if (!dirty.value) return
  if (!(await confirmDialog({ title: 'Discard changes?', message: 'Your edits to .env have not been saved.', confirmText: 'Discard', danger: true }))) return
  reset()
}

function onKey(e) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    save()
  }
}

// Called by the project view before switching tab / leaving.
async function confirmLeave() {
  if (!dirty.value) return true
  const ok = await confirmDialog({ title: 'Discard changes?', message: 'Your edits to .env have not been saved.', confirmText: 'Discard', danger: true })
  if (ok) reset()
  return ok
}
defineExpose({ confirmLeave })
</script>

<template>
  <div class="dt-body env" @keydown="onKey">
    <div class="dt-bar">
      <slot name="left" />
      <span class="dt-spacer"></span>
      <span class="muted dt-hint env-state">{{ dirty ? 'Unsaved changes' : '' }}</span>
      <div class="seg">
        <button :class="{ on: mode === 'table' }" @click="setMode('table')">Table</button>
        <button :class="{ on: mode === 'text' }" @click="setMode('text')">Text</button>
      </div>
      <button class="btn small" :disabled="!dirty" @click="revert">Revert</button>
      <button class="btn small primary" :disabled="!dirty || saving" @click="save">Save</button>
    </div>

    <div v-if="loadError" class="empty-ok dt-msg">{{ loadError }}</div>
    <template v-else>
      <div v-if="missing.length" class="pj-notice info env-missing">
        <Icon name="info" :size="15" />
        <span>
          Used in the compose file but not set:
          <button v-for="k in missing" :key="k" class="env-chip" @click="addRow(k, true)">{{ k }}</button>
        </span>
        <button class="btn small" @click="addMissing"><Icon name="plus" :size="13" /><span>Add All</span></button>
      </div>

      <textarea
        v-if="mode === 'text'"
        v-model="text"
        class="dt-yaml dt-yaml-edit"
        spellcheck="false"
        autocomplete="off"
        placeholder="KEY=value"
      ></textarea>

      <div v-else ref="tableRef" class="card env-table">
        <div class="env-row env-head"><span>Name</span><span>Value</span><span></span></div>
        <div v-for="it in entries" :key="it.id" class="env-row" :data-row="it.id">
          <div class="env-keycell">
            <input
              v-model="it.key"
              class="text-in env-key"
              :class="{ bad: problem(it) }"
              list="env-suggest"
              placeholder="NAME"
              spellcheck="false"
              autocomplete="off"
              @change="onKeyChange(it)"
            />
            <span v-if="problem(it)" class="env-tag bad">{{ problem(it) }}</span>
            <span v-else-if="unused(it)" class="env-tag">unused</span>
          </div>
          <div class="env-valcell">
            <input
              v-model="it.value"
              class="text-in env-val"
              :class="{ masked: isSecretKey(it.key) && !revealed.has(it.id) }"
              placeholder="value"
              spellcheck="false"
              autocomplete="off"
            />
            <button v-if="isSecretKey(it.key)" class="mini-btn" @click="toggleReveal(it)">
              <Icon :name="revealed.has(it.id) ? 'eye-off' : 'eye'" :size="14" />
            </button>
          </div>
          <button class="mini-btn" @click="removeRow(it)"><Icon name="x" :size="13" /></button>
        </div>
        <div v-if="!entries.length && !loading" class="sub-empty">
          {{ exists ? 'No variables in .env yet.' : 'No .env file yet. Add a variable to create one.' }}
        </div>
        <div class="env-add">
          <button class="btn small" @click="addRow()"><Icon name="plus" :size="13" /><span>Add Variable</span></button>
        </div>
      </div>
      <datalist id="env-suggest">
        <option v-for="k in suggestions" :key="k" :value="k" />
      </datalist>
    </template>
  </div>
</template>

<style scoped>
.env-state { min-width: 96px; text-align: right; }
.env-missing span { line-height: 1.9; }
.env-chip {
  margin: 0 0 0 6px;
  padding: 1px 8px;
  border-radius: 999px;
  border: 1px solid rgba(96, 165, 250, 0.4);
  background: rgba(59, 130, 246, 0.15);
  color: #fff;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11.5px;
  cursor: pointer;
}
.env-chip:hover { background: rgba(59, 130, 246, 0.3); }
.env-table { flex: 1; min-height: 0; overflow-y: auto; padding: 4px 0; }
.env-row {
  display: grid;
  grid-template-columns: minmax(160px, 1fr) minmax(200px, 1.6fr) 28px;
  align-items: center;
  gap: 10px;
  padding: 6px 14px;
}
.env-head { font-size: 11px; color: var(--c-text-3); padding-top: 6px; padding-bottom: 2px; }
.env-keycell, .env-valcell { display: flex; align-items: center; gap: 6px; min-width: 0; }
.env-row .text-in {
  flex: 1;
  min-width: 0;
  height: 30px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.env-key.bad { color: var(--c-warn-text); }
.env-val.masked { -webkit-text-security: disc; text-security: disc; }
.env-tag { flex: none; font-size: 10.5px; padding: 1px 7px; border-radius: 999px; background: rgba(148, 163, 184, 0.14); color: #94a3b8; }
.env-tag.bad { background: rgba(245, 158, 11, 0.16); color: var(--c-warn-text); }
.env-add { padding: 8px 14px 6px; }
</style>
