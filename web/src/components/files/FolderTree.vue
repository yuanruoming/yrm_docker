<script setup>
// Folder chooser with every location and its folders. A click selects a folder and opens it.
import { computed, nextTick, onMounted, ref } from 'vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { isWithin, joinPath, parentPath, rootOf, sortItems } from '../../lib/files'
import { labelOf, roots } from './useFiles'

const dir = defineModel({ type: String, required: true })
const readOnly = defineModel('readOnly', { type: Boolean })
const emit = defineEmits(['error'])

const content = ref(new Map()) // path → { folders, writable }
const opened = ref(new Set())
const listRef = ref(null)

const rows = computed(() => {
  const out = []
  const add = (f, depth) => {
    const inside = content.value.get(f.path)?.folders
    const open = opened.value.has(f.path) && !!inside
    out.push({ ...f, depth, open, leaf: inside?.length === 0 })
    if (open) inside.forEach((c) => add(c, depth + 1))
  }
  roots.value.filter((r) => r.available).forEach((r) => add({ name: labelOf(r.path), path: r.path }, 0))
  return out
})

async function open(path) {
  opened.value.add(path)
  try {
    const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(path)}`)
    const folders = sortItems(data.items.filter((i) => i.dir && !i.broken), 'name')
      .map((i) => ({ name: i.name, path: joinPath(path, i.name), readOnly: i.readOnly }))
    content.value.set(path, { folders, writable: data.writable })
    if (path === dir.value) readOnly.value = !data.writable
  } catch (e) {
    opened.value.delete(path)
    if (path === dir.value) emit('error', e.message)
  }
}

function pick(f) {
  emit('error', '')
  dir.value = f.path
  readOnly.value = content.value.get(f.path)?.writable === false
  if (!f.open) open(f.path)
}

function flip(f) {
  if (!f.open) return open(f.path)
  opened.value.delete(f.path)
  // The selected folder must stay visible.
  if (dir.value !== f.path && isWithin(dir.value, f.path)) pick({ ...f, open: true })
}

onMounted(async () => {
  const root = rootOf(dir.value, roots.value.map((r) => r.path))
  const chain = []
  for (let p = dir.value; root && isWithin(p, root); p = parentPath(p)) chain.push(p)
  await Promise.all(chain.map(open))
  await nextTick()
  listRef.value?.querySelector('.ft-row.on')?.scrollIntoView({ block: 'center' })
})
</script>

<template>
  <div ref="listRef" class="ft">
    <div v-for="f in rows" :key="f.path" class="ft-row" :class="{ on: f.path === dir, off: f.readOnly }" :style="{ paddingLeft: `${4 + f.depth * 20}px` }">
      <button v-if="!f.leaf" type="button" class="ft-arrow" :class="{ open: f.open }" tabindex="-1" @click="flip(f)"><Icon name="chevron" :size="14" /></button>
      <i v-else class="ft-arrow"></i>
      <button type="button" class="ft-name" :disabled="f.readOnly" @click="pick(f)">
        <Icon :name="f.depth ? 'folder' : 'disk'" :size="16" :stroke="1.7" /><span>{{ f.name }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.ft {
  height: 260px;
  overflow-y: auto;
  padding: 5px;
  border: 1px solid var(--c-border);
  border-radius: var(--r-md);
  background: var(--c-surface);
}
.ft-row { display: flex; align-items: center; height: 34px; border-radius: 8px; }
.ft-row:hover:not(.off) { background: var(--c-hover); }
.ft-row.on, .ft-row.on:hover { background: var(--c-accent-soft); }
.ft-row.off .ft-name { opacity: 0.4; cursor: default; }
.ft-arrow { flex: none; display: grid; place-items: center; width: 22px; height: 24px; padding: 0; border: none; border-radius: 6px; background: none; color: var(--c-text-3); }
button.ft-arrow { cursor: pointer; }
button.ft-arrow:hover { background: var(--c-hover); color: var(--c-text); }
.ft-arrow .ico { transform: rotate(-90deg); transition: transform 0.12s ease; }
.ft-arrow.open .ico { transform: none; }
.ft-name {
  flex: 1;
  min-width: 0;
  height: 100%;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 0 8px 0 4px;
  border: none;
  background: none;
  color: var(--c-text);
  font: inherit;
  font-size: var(--fs-md);
  text-align: left;
  cursor: pointer;
}
.ft-name span { overflow: hidden; text-overflow: ellipsis; white-space: pre; }
.ft-name .ico { flex: none; color: #7dd3fc; }
.phone .ft-row { height: 44px; }
.phone .ft-arrow { width: 34px; height: 44px; }
.phone .ft-name { font-size: 15px; }
</style>
