<script setup>
// Shows a small text file; Edit makes it editable. The server keeps its encoding and line
// ends, and refuses to save over changes made by something else meanwhile.
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import CodeArea from '../CodeArea.vue'
import Icon from '../Icon.vue'
import YamlText from '../YamlText'
import ViewerFrame from './ViewerFrame.vue'
import { apiFetch } from '../../lib/api'
import { confirmDialog } from '../../lib/confirm'
import { countLines, indent, indentUnit, wrapsByDefault } from '../../lib/textEdit'
import { toast } from '../../lib/toast'
import { isYaml } from '../../lib/yaml'
import { refresh } from './useFiles'
import { loadText, textFile, viewer } from './viewer'

const item = computed(() => (viewer.kind === 'text' ? viewer.list[viewer.index] : null))
const file = ref(null) // { content, version, locked }
const editing = ref(false)
const draft = ref('')
const saving = ref(false)
const wrap = ref(false)
const dirty = computed(() => editing.value && draft.value !== file.value.content)

const pre = ref(null)
const area = ref(null)
const body = computed(() => area.value?.el || pre.value) // what scrolls
const yaml = computed(() => !!item.value && isYaml(item.value.name))
const gutter = ref(null)
const lines = computed(() => (file.value ? countLines(editing.value ? draft.value : file.value.content) : 0))
const numbers = computed(() => Array.from({ length: lines.value }, (_, i) => i + 1).join('\n'))

const syncGutter = () => { if (gutter.value && body.value) gutter.value.style.transform = `translateY(${-body.value.scrollTop}px)` }

watch(item, async (it) => {
  editing.value = false
  file.value = it ? textFile.value : null
  if (!it) return
  wrap.value = wrapsByDefault(it.name)
  await nextTick()
  body.value?.focus({ preventScroll: true })
}, { immediate: true })

// Keeps the place in the file when the element changes.
async function setEditing(on) {
  const { scrollTop, scrollLeft } = body.value
  editing.value = on
  await nextTick()
  if (on) body.value.setSelectionRange(0, 0)
  body.value.focus({ preventScroll: true })
  Object.assign(body.value, { scrollTop, scrollLeft })
  syncGutter()
}
function startEdit() {
  draft.value = file.value.content
  setEditing(true)
}

async function toggleWrap() {
  wrap.value = !wrap.value
  await nextTick()
  area.value?.sync()
  syncGutter()
}

async function mayLeave() {
  if (saving.value) return false
  return !dirty.value || confirmDialog({
    title: 'Discard changes?',
    message: `Your edits to ${item.value.name} have not been saved.`,
    confirmText: 'Discard',
    danger: true,
  })
}

async function save(force = false) {
  if (saving.value || !dirty.value) return
  const { path, name } = item.value
  const content = draft.value
  saving.value = true
  let changed = false
  try {
    const { version } = await apiFetch('/api/files/text', {
      method: 'PUT',
      body: JSON.stringify({ path, content, version: file.value.version, force }),
    })
    file.value = { ...file.value, content, version }
    await setEditing(false)
    toast.success(`${name} saved`, { name })
    refresh()
  } catch (e) {
    changed = !!e.data?.changed
    if (!changed) toast.error(`Could not save ${name}: ${e.message}`, { name })
  } finally {
    saving.value = false
  }
  if (!changed) return
  const answer = await confirmDialog({
    title: 'This file has changed',
    message: `Something else changed ${name} after you opened it. Reload drops your edits, Overwrite drops the other changes.`,
    otherText: 'Reload',
    confirmText: 'Overwrite',
    danger: true,
  })
  if (answer === 'other') {
    try {
      file.value = await loadText(item.value)
      editing.value = false
    } catch (e) {
      toast.error(`Could not reload ${name}: ${e.message}`, { name })
    }
  } else if (answer) {
    save(true)
  }
}

// ---- Keyboard ----
// Goes through the browser's own editing, so Ctrl+Z undoes it.
function onTab(back) {
  const el = body.value
  const edit = indent(el.value, el.selectionStart, el.selectionEnd, indentUnit(draft.value), back)
  if (!edit) return
  const { scrollTop, scrollLeft } = el
  el.setSelectionRange(edit.from, edit.to)
  if (edit.text ? !document.execCommand('insertText', false, edit.text) : !document.execCommand('delete')) {
    el.setRangeText(edit.text)
    draft.value = el.value
  }
  el.setSelectionRange(edit.start, edit.end)
  Object.assign(el, { scrollTop, scrollLeft })
}
const keys = (e) => (e.key === 'Tab' && editing.value && e.target === body.value ? () => onTab(e.shiftKey) : null)

function onSaveKey(e) {
  if (!(e.ctrlKey || e.metaKey) || e.altKey || e.key.toLowerCase() !== 's') return
  e.preventDefault()
  save()
}
const beforeUnload = (e) => { if (dirty.value) e.preventDefault() }
function listen(on) {
  const what = on ? 'addEventListener' : 'removeEventListener'
  window[what]('keydown', onSaveKey)
  window[what]('beforeunload', beforeUnload)
}
watch(editing, listen)
onUnmounted(() => listen(false))
</script>

<template>
  <ViewerFrame kind="text" count="" :keys="keys" :before-close="mayLeave">
    <template #actions>
      <template v-if="file">
        <template v-if="editing">
          <button class="btn small" :disabled="saving" @click="setEditing(false)">Cancel</button>
          <button class="btn small primary" :class="{ busy: saving }" :disabled="saving || !dirty" @click="save()">Save</button>
        </template>
        <button v-else-if="!file.locked" class="btn small" @click="startEdit"><Icon name="edit" :size="13" /><span>Edit</span></button>
        <span v-else-if="file.locked === 'compose'" class="tv-note">Edit on the Compose page</span>
        <button class="icon-btn" :class="{ 'tv-on': wrap }" tabindex="-1" @click="toggleWrap"><Icon name="wrap" :size="16" /></button>
      </template>
    </template>
    <div class="tv" :class="{ wrap }">
      <template v-if="file">
        <div v-if="!wrap" class="tv-gutter"><pre ref="gutter">{{ numbers }}</pre></div>
        <CodeArea v-if="editing" ref="area" v-model="draft" class="tv-body tv-edit" :yaml="yaml" :readonly="saving" @scroll="syncGutter" />
        <pre v-else ref="pre" class="tv-body" tabindex="0" @scroll="syncGutter"><YamlText v-if="yaml" :text="file.content" /><template v-else>{{ file.content }}</template></pre>
      </template>
    </div>
  </ViewerFrame>
</template>

<style scoped>
.tv { flex: 1; min-height: 0; display: flex; background: #0b0f17; }
.tv-gutter, .tv-body {
  margin: 0;
  padding: 12px 16px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  line-height: 20px;
  tab-size: 4;
}
.tv-gutter { flex: none; min-width: 52px; padding-right: 10px; overflow: hidden; border-right: 1px solid var(--c-border); color: var(--c-text-3); text-align: right; }
.tv-gutter pre { margin: 0; font: inherit; -webkit-user-select: none; user-select: none; }
.tv-body { flex: 1; min-width: 0; overflow: auto; border: none; border-radius: 0; outline: none; resize: none; background: none; color: #e2e8f0; white-space: pre; }
.tv.wrap .tv-body { padding: 14px 24px; white-space: pre-wrap; overflow-wrap: anywhere; }
.tv-edit { background: #0e1420; }
.tv-note { flex: none; font-size: var(--fs-sm); color: var(--c-text-3); }
.tv-on { color: var(--c-accent-text); }
</style>
