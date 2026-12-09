<script setup>
import { ref, watch } from 'vue'
import { apiFetch } from '../lib/api'
import { useEscape } from '../lib/escape'

const props = defineProps({
  open: Boolean,
  initialPath: { type: String, default: '' },
})

const emit = defineEmits(['close', 'select'])
useEscape(() => props.open, () => emit('close'))

const currentPath = ref('')
const roots = ref([])
const dirs = ref([])
const newFolderName = ref('')
const errorMsg = ref('')
const loading = ref(false)

async function loadDir(path) {
  loading.value = true
  errorMsg.value = ''
  try {
    const q = path ? `?path=${encodeURIComponent(path)}` : ''
    const data = await apiFetch(`/api/docker/compose/browse${q}`)
    currentPath.value = data.path || ''
    roots.value = data.roots || []
    dirs.value = data.dirs || []
  } catch (e) {
    errorMsg.value = e.message || 'Failed to browse directory'
  } finally {
    loading.value = false
  }
}

function goUp() {
  const cur = currentPath.value.replace(/\/+$/, '')
  if (roots.value.includes(cur)) return
  const idx = cur.lastIndexOf('/')
  if (idx > 0) {
    loadDir(cur.slice(0, idx))
  } else if (idx === 0) {
    loadDir('/')
  }
}

async function createFolder() {
  const name = newFolderName.value.trim()
  if (!name) return
  const target = `${currentPath.value.replace(/\/+$/, '')}/${name}`
  try {
    await apiFetch('/api/docker/compose/mkdir', {
      method: 'POST',
      body: JSON.stringify({ path: target }),
    })
    newFolderName.value = ''
    await loadDir(target)
  } catch (e) {
    errorMsg.value = e.message || 'Failed to create folder'
  }
}

watch(() => props.open, (val) => {
  if (val) {
    newFolderName.value = ''
    loadDir(props.initialPath)
  }
})
</script>

<template>
  <div v-if="open" class="fp-backdrop">
    <div class="fp-card">
      <header class="fp-head">
        <h3>Select Folder</h3>
        <button class="close-x" @click="emit('close')">×</button>
      </header>

      <div class="fp-roots" v-if="roots.length > 1">
        <button
          v-for="r in roots"
          :key="r"
          class="btn small"
          :class="{ active: currentPath.startsWith(r) }"
          @click="loadDir(r)"
        >{{ r }}</button>
      </div>

      <div class="fp-pathbar">
        <button class="btn small" :disabled="roots.includes(currentPath)" @click="goUp">↑ Up</button>
        <code class="fp-cur">{{ currentPath }}</code>
      </div>

      <div class="fp-list">
        <button
          v-for="d in dirs"
          :key="d.path"
          class="fp-row"
          @click="loadDir(d.path)"
        >
          <span class="fp-ico">📁</span>
          <span class="fp-name">{{ d.name }}</span>
          <span v-if="d.hasCompose" class="fp-tag">compose</span>
        </button>
        <div v-if="!dirs.length && !loading" class="fp-empty">Empty folder</div>
      </div>

      <div class="fp-mkdir">
        <input v-model="newFolderName" class="text-in" placeholder="New folder name" @keydown.enter.prevent="createFolder" />
        <button class="btn" @click="createFolder">New Folder</button>
      </div>

      <p v-if="errorMsg" class="msg-err">{{ errorMsg }}</p>

      <div class="fp-actions">
        <button class="btn" @click="emit('close')">Cancel</button>
        <button class="btn primary" @click="emit('select', currentPath)">Select This Folder</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.fp-backdrop {
  position: fixed;
  inset: 0;
  z-index: 82;
  background: rgba(0, 0, 0, 0.6);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.fp-card {
  width: min(500px, 94vw);
  background: rgba(20, 25, 38, 0.97);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 18px;
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  color: #f3f6fc;
}
.fp-head { display: flex; justify-content: space-between; align-items: center; }
.fp-head h3 { font-size: 15px; }
.close-x { background: none; border: none; color: #fff; font-size: 22px; cursor: pointer; line-height: 1; }
.fp-roots { display: flex; gap: 6px; flex-wrap: wrap; }
.fp-pathbar { display: flex; align-items: center; gap: 8px; }
.fp-cur {
  flex: 1;
  padding: 6px 10px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.06);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fp-list {
  height: 220px;
  overflow-y: auto;
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.03);
  padding: 6px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.fp-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: #f3f6fc;
  cursor: pointer;
  text-align: left;
  font-size: 13px;
}
.fp-row:hover { background: rgba(255, 255, 255, 0.08); }
.fp-name { flex: 1; }
.fp-tag {
  font-size: 10px;
  padding: 2px 6px;
  border-radius: 999px;
  background: rgba(59, 130, 246, 0.25);
  color: #93c5fd;
}
.fp-empty { margin: auto; font-size: 12px; color: rgba(255, 255, 255, 0.45); }
.fp-mkdir { display: flex; gap: 8px; }
.text-in {
  flex: 1;
  padding: 8px 10px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 12px;
  outline: none;
}
.fp-actions { display: flex; justify-content: flex-end; gap: 8px; }
.msg-err { color: #fca5a5; font-size: 12px; }
.btn {
  padding: 7px 12px;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
}
.btn.small { padding: 5px 9px; }
.btn.primary { background: #3b82f6; border-color: #60a5fa; }
.btn.active { background: rgba(59, 130, 246, 0.28); border-color: #60a5fa; }
.btn:disabled { opacity: 0.4; cursor: default; }
</style>
