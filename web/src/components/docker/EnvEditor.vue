<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { toast } from '../../lib/toast'
import {
  parseEnv, serializeEnv, sameEnv, newEntry, yamlVariables, yamlUsesEnvFile, suggestedValue,
  KEY_RE, isSecretKey,
} from '../../lib/envfile'

// The project's .env: a table (or the raw text) with hints taken from the compose file.
// Variables the compose file uses but .env lacks appear as dimmed rows in the same table;
// typing a value turns one into a real entry. Saving only writes the file; applying it is
// left to Build (the pending-change badge shows up).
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
const ghostVals = ref({}) // values typed into the dimmed "not set" rows, by name
const offered = ref('') // focused "not set" row showing a suggested value; not an edit until typed in
const tableRef = ref(null)

const tableEntries = () => {
  const extra = missing.value
    .filter((k) => (ghostVals.value[k] || '') !== '')
    .map((k) => newEntry(k, ghostVals.value[k]))
  return [...items.value, ...extra]
}
const content = computed(() => (mode.value === 'text' ? text.value : serializeEnv(tableEntries())))
const dirty = computed(() => !loading.value && !loadError.value && !sameEnv(content.value, original.value))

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
  ghostVals.value = {}
  offered.value = ''
}

function setMode(m) {
  if (m === mode.value) return
  if (m === 'text') {
    text.value = serializeEnv(tableEntries())
    ghostVals.value = {}
  } else {
    items.value = parseEnv(text.value)
  }
  mode.value = m
}

// ---- hints from the compose file ----
const yamlVars = computed(() => yamlVariables(yaml.value))
const usesEnvFile = computed(() => yamlUsesEnvFile(yaml.value))
const entries = computed(() => items.value.filter((it) => it.kind === 'kv'))
const keys = computed(() => new Set(entries.value.map((it) => it.key.trim())))
const missing = computed(() => [...yamlVars.value.keys()].filter((k) => !keys.value.has(k)))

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

// A "not set" row: the compose default (if any) is only a placeholder, since compose
// already uses it; values like TZ / PUID / PGID are offered when the field is focused.
function ghostPlaceholder(k) {
  const def = yamlVars.value.get(k)
  return def ? `Default: ${def}` : 'Not set'
}
function onGhostFocus(e, k) {
  if (ghostVals.value[k] || yamlVars.value.get(k)) return
  if (!suggestedValue(k)) return
  offered.value = k
  nextTick(() => e.target.select())
}
function setGhost(k, v) {
  offered.value = ''
  ghostVals.value = { ...ghostVals.value, [k]: v }
}

function removeRow(it) {
  items.value = items.value.filter((x) => x !== it)
}

// Picking a suggested name fills its usual value when the value is still empty.
function onKeyChange(it) {
  it.key = it.key.trim()
  if (!it.value && it.key) it.value = suggestedValue(it.key, yamlVars.value.get(it.key))
}

function toggleReveal(id) {
  const s = new Set(revealed.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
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
    ghostVals.value = {}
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

// Last, so every computed it touches already exists.
watch(() => [props.active, props.dir], ([on]) => { if (on && !dirty.value) load() }, { immediate: true })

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
      <textarea
        v-if="mode === 'text'"
        v-model="text"
        class="dt-yaml dt-yaml-edit"
        spellcheck="false"
        autocomplete="off"
        placeholder="KEY=value"
      ></textarea>

      <div v-else ref="tableRef" class="card env-table">
        <template v-if="entries.length || missing.length">
          <div class="env-row env-head"><span>Name</span><span>Value</span><span></span></div>
          <div v-for="it in entries" :key="it.id" class="env-row" :data-row="it.id">
            <div class="env-keycell">
              <input
                v-model="it.key"
                class="text-in env-key"
                :class="{ bad: problem(it) }"
                placeholder="NAME"
                spellcheck="false"
                autocomplete="off"
                @change="onKeyChange(it)"
              />
              <span v-if="problem(it)" class="env-tag bad">{{ problem(it) }}</span>
              <span v-else-if="unused(it)" class="env-tag">unused</span>
            </div>
            <div class="env-valcell" :class="{ secret: isSecretKey(it.key) }">
              <input
                v-model="it.value"
                class="text-in env-val"
                :class="{ masked: isSecretKey(it.key) && !revealed.has(it.id) }"
                placeholder="value"
                spellcheck="false"
                autocomplete="off"
              />
              <button v-if="isSecretKey(it.key)" class="eye-btn" tabindex="-1" @click="toggleReveal(it.id)">
                <Icon :name="revealed.has(it.id) ? 'eye-off' : 'eye'" :size="14" />
              </button>
            </div>
            <button class="mini-btn" @click="removeRow(it)"><Icon name="x" :size="13" /></button>
          </div>
          <div v-for="k in missing" :key="'g:' + k" class="env-row ghost">
            <div class="env-keycell">
              <input :value="k" class="text-in env-key" readonly tabindex="-1" />
            </div>
            <div class="env-valcell" :class="{ secret: isSecretKey(k) }">
              <input
                :value="ghostVals[k] || (offered === k ? suggestedValue(k) : '')"
                class="text-in env-val"
                :class="{ masked: isSecretKey(k) && !revealed.has('g:' + k) }"
                :placeholder="ghostPlaceholder(k)"
                spellcheck="false"
                autocomplete="off"
                @focus="onGhostFocus($event, k)"
                @blur="offered = ''"
                @input="setGhost(k, $event.target.value)"
              />
              <button v-if="isSecretKey(k)" class="eye-btn" tabindex="-1" @click="toggleReveal('g:' + k)">
                <Icon :name="revealed.has('g:' + k) ? 'eye-off' : 'eye'" :size="14" />
              </button>
            </div>
            <span></span>
          </div>
          <div class="env-add">
            <button class="btn small" @click="addRow()"><Icon name="plus" :size="13" /><span>Add Variable</span></button>
          </div>
        </template>
        <div v-else-if="!loading" class="env-empty">
          <p class="muted">{{ exists ? 'No variables in .env yet.' : 'No .env file yet.' }}</p>
          <button class="btn small" @click="addRow()"><Icon name="plus" :size="13" /><span>Add Variable</span></button>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.env-state { flex: 0 1 96px; min-width: 0; text-align: right; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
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
.env-valcell { position: relative; }
.env-row .text-in {
  flex: 1;
  min-width: 0;
  height: 30px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
}
.env-valcell.secret .text-in { padding-right: 32px; }
.env-key.bad { color: var(--c-warn-text); }
.ghost .env-key { color: var(--c-text-3); background: transparent; border-style: dashed; cursor: default; }
.ghost .env-key:focus { outline: none; }
.env-tag { flex: none; font-size: 10.5px; padding: 1px 7px; border-radius: 999px; background: rgba(148, 163, 184, 0.14); color: #94a3b8; }
.env-tag.bad { background: rgba(245, 158, 11, 0.16); color: var(--c-warn-text); }
.env-add { padding: 8px 14px 6px; }
.env-empty {
  height: 100%;
  min-height: 180px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
}
.env-empty p { margin: 0; font-size: 13px; }
/* Phone: the value below the name, both over the full width. */
.phone .env-state { display: none; }
.phone .env-head { display: none; }
.phone .env-row { grid-template: 'key del' auto 'val val' auto / 1fr 38px; gap: 6px 8px; padding: 12px 14px; }
.phone .env-row + .env-row { border-top: 1px solid var(--c-border); }
.phone .env-valcell { grid-area: val; }
.phone .env-row .text-in { height: 42px; font-size: 14px; }
.phone .env-key, .phone .ghost .env-key { border-color: transparent; background: none; padding-left: 0; }
</style>
