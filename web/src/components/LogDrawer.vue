<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useEscape } from '../lib/escape'

const props = defineProps({
  open: Boolean,
  container: { type: Object, default: null },
})

const emit = defineEmits(['close'])
useEscape(() => props.open, () => emit('close'))

const lines = ref([])
const filterText = ref('')
const autoScroll = ref(true)
const status = ref('connecting')
const logBoxRef = ref(null)
let ws = null

const visibleLines = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  if (!q) return lines.value
  return lines.value.filter((l) => l.toLowerCase().includes(q))
})

function connect() {
  disconnect()
  if (!props.container?.id) return
  lines.value = []
  status.value = 'connecting'

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const url = `${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(props.container.id)}/logs?tail=300`
  ws = new WebSocket(url)

  ws.onopen = () => { status.value = 'live' }
  ws.onclose = () => { status.value = 'closed' }
  ws.onerror = () => { status.value = 'error' }
  ws.onmessage = async (ev) => {
    const text = typeof ev.data === 'string' ? ev.data : await ev.data.text()
    const newLines = text.replace(/\r\n/g, '\n').split('\n')
    for (let i = 0; i < newLines.length; i++) {
      if (i === newLines.length - 1 && newLines[i] === '') continue
      lines.value.push(newLines[i])
    }
    if (lines.value.length > 2000) {
      lines.value.splice(0, lines.value.length - 2000)
    }
    if (autoScroll.value) {
      await nextTick()
      if (logBoxRef.value) {
        logBoxRef.value.scrollTop = logBoxRef.value.scrollHeight
      }
    }
  }
}

function disconnect() {
  if (ws) {
    ws.close()
    ws = null
  }
}

function copyLogs() {
  navigator.clipboard?.writeText(visibleLines.value.join('\n'))
}

watch(() => [props.open, props.container?.id], ([isOpen]) => {
  if (isOpen) connect()
  else disconnect()
})

onUnmounted(disconnect)
</script>

<template>
  <div v-if="open && container" class="drawer-backdrop">
    <div class="drawer-panel">
      <header class="drawer-head">
        <div class="drawer-title">
          <span class="dot" :class="status"></span>
          <span>Logs · {{ container.name }}</span>
        </div>
        <div class="drawer-tools">
          <input v-model="filterText" class="filter-in" placeholder="Filter..." />
          <label class="auto-chk">
            <input type="checkbox" v-model="autoScroll" /> Follow
          </label>
          <button class="btn small" @click="copyLogs">Copy</button>
          <button class="close-x" @click="emit('close')">×</button>
        </div>
      </header>

      <pre ref="logBoxRef" class="log-body">{{ visibleLines.join('\n') || 'Waiting for logs...' }}</pre>
    </div>
  </div>
</template>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: 75;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(4px);
  display: flex;
  justify-content: flex-end;
}
.drawer-panel {
  width: min(760px, 95vw);
  height: 100%;
  background: #0d111a;
  border-left: 1px solid rgba(255, 255, 255, 0.14);
  display: flex;
  flex-direction: column;
  color: #e2e8f0;
}
.drawer-head {
  padding: 12px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.drawer-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #64748b;
}
.dot.live { background: #22c55e; }
.dot.error { background: #ef4444; }
.drawer-tools {
  display: flex;
  align-items: center;
  gap: 10px;
}
.filter-in {
  padding: 5px 9px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: #fff;
  font-size: 12px;
  width: 150px;
  outline: none;
}
.auto-chk {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  cursor: pointer;
}
.btn.small {
  padding: 5px 10px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.close-x {
  background: none;
  border: none;
  color: #fff;
  font-size: 22px;
  cursor: pointer;
  line-height: 1;
}
.log-body {
  flex: 1;
  overflow: auto;
  padding: 14px 16px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
  color: #cbd5e1;
}
</style>
