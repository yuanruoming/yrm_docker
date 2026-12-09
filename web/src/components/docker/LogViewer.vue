<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'

// Live logs of one or more containers, merged by timestamp like `docker compose logs`:
//   nginx   | GET / 200
//   apache  | [error] ...
// sources: [{ id, label }] — label is the service name shown as the line prefix.
const props = defineProps({
  sources: { type: Array, default: () => [] },
  active: Boolean, // connect only while visible
  initialFilter: { type: String, default: '' },
  name: { type: String, default: '' }, // download file name
})

const MAX_LINES = 3000
const TAIL = 300
const COLORS = ['#60a5fa', '#f472b6', '#34d399', '#fbbf24', '#a78bfa', '#f87171', '#22d3ee', '#fb923c']

const lines = ref([]) // { t, seq, src, text }
const filter = ref(props.initialFilter) // '' = all sources
const search = ref('')
const follow = ref(true)
const boxRef = ref(null)
const states = ref({}) // id -> 'connecting' | 'live' | 'closed'

let sockets = []
let seq = 0

const multi = computed(() => props.sources.length > 1)
const labelWidth = computed(() => Math.max(...props.sources.map((s) => s.label.length), 4))

function colorOf(id) {
  const i = props.sources.findIndex((s) => s.id === id)
  return COLORS[(i < 0 ? 0 : i) % COLORS.length]
}

function labelOf(id) {
  return props.sources.find((s) => s.id === id)?.label || ''
}

const visible = computed(() => {
  const q = search.value.trim().toLowerCase()
  return lines.value.filter((l) =>
    (!filter.value || l.src === filter.value) && (!q || l.text.toLowerCase().includes(q))
  )
})

const status = computed(() => {
  const vals = Object.values(states.value)
  if (!vals.length) return 'closed'
  if (vals.some((v) => v === 'live')) return 'live'
  if (vals.some((v) => v === 'connecting')) return 'connecting'
  return 'closed'
})

// "2026-12-10T08:00:00.123456789Z message" → { t, text }
function parseLine(raw) {
  const m = /^(\d{4}-\d\d-\d\dT[\d:.]+(?:Z|[+-]\d\d:\d\d))\s?(.*)$/.exec(raw)
  if (!m) return { t: Date.now(), text: raw }
  const t = Date.parse(m[1])
  return { t: Number.isNaN(t) ? Date.now() : t, text: m[2] }
}

// Insert keeping time order (history from several containers arrives in bursts).
function insert(entry) {
  const arr = lines.value
  let lo = 0
  let hi = arr.length
  if (!arr.length || arr[arr.length - 1].t <= entry.t) {
    arr.push(entry)
  } else {
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (arr[mid].t <= entry.t) lo = mid + 1
      else hi = mid
    }
    arr.splice(lo, 0, entry)
  }
}

async function scrollToEnd() {
  if (!follow.value) return
  await nextTick()
  if (boxRef.value) boxRef.value.scrollTop = boxRef.value.scrollHeight
}

function connectOne(src) {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const ws = new WebSocket(`${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(src.id)}/logs?tail=${TAIL}`)
  let rest = ''
  states.value = { ...states.value, [src.id]: 'connecting' }
  ws.onopen = () => { states.value = { ...states.value, [src.id]: 'live' } }
  ws.onclose = () => { states.value = { ...states.value, [src.id]: 'closed' } }
  ws.onmessage = async (ev) => {
    const text = typeof ev.data === 'string' ? ev.data : await ev.data.text()
    const parts = (rest + text.replace(/\r\n/g, '\n')).split('\n')
    rest = parts.pop() // incomplete last line waits for the next chunk
    for (const raw of parts) {
      const { t, text: body } = parseLine(raw)
      insert({ t, seq: seq++, src: src.id, text: body })
    }
    if (lines.value.length > MAX_LINES) lines.value.splice(0, lines.value.length - MAX_LINES)
    scrollToEnd()
  }
  return ws
}

function connect() {
  disconnect()
  lines.value = []
  states.value = {}
  sockets = props.sources.map(connectOne)
}

function disconnect() {
  for (const ws of sockets) ws.close()
  sockets = []
}

function onScroll() {
  const el = boxRef.value
  if (!el) return
  // Scrolling up pauses following; scrolling back to the bottom resumes it.
  follow.value = el.scrollHeight - el.scrollTop - el.clientHeight < 40
}

function visibleText(withTime) {
  return visible.value.map((l) =>
    (withTime ? new Date(l.t).toISOString() + ' ' : '') +
    (multi.value ? `${labelOf(l.src).padEnd(labelWidth.value)} | ` : '') + l.text
  ).join('\n')
}

function copyVisible() {
  navigator.clipboard?.writeText(visibleText(false))
}

function downloadVisible() {
  const blob = new Blob([visibleText(true) + '\n'], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')
  a.href = url
  a.download = `${props.name || 'logs'}-${stamp}.txt`
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function fmtTime(t) {
  const d = new Date(t)
  return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
}

const sourceKey = computed(() => props.sources.map((s) => s.id).join(','))

watch(() => [props.active, sourceKey.value], ([on]) => {
  if (on && props.sources.length) connect()
  else disconnect()
}, { immediate: true })

watch(() => props.initialFilter, (v) => { filter.value = v })

onUnmounted(disconnect)
</script>

<template>
  <div class="lv">
    <div class="lv-bar">
      <slot name="left" />
      <span class="lv-spacer"></span>
      <select v-if="multi" v-model="filter" class="text-in lv-select" title="Show one service">
        <option value="">All services</option>
        <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.label }}</option>
      </select>
      <input v-model="search" class="text-in lv-search" placeholder="Filter lines…" />
      <span class="lv-status" :class="status" :title="status"></span>
      <button class="btn small" :class="{ primary: follow }" title="Keep scrolling to new lines" @click="follow = !follow; scrollToEnd()">Follow</button>
      <button class="btn small" title="Copy shown lines" @click="copyVisible">Copy</button>
      <button class="btn small" title="Download shown lines as .txt" @click="downloadVisible">Download</button>
    </div>
    <div ref="boxRef" class="lv-box selectable" @scroll="onScroll">
      <div v-for="l in visible" :key="l.seq" class="lv-line">
        <span class="lv-time">{{ fmtTime(l.t) }}</span>
        <span v-if="multi" class="lv-src" :style="{ color: colorOf(l.src), minWidth: labelWidth + 'ch' }">{{ labelOf(l.src) }}</span>
        <span v-if="multi" class="lv-pipe">|</span>
        <span class="lv-text">{{ l.text }}</span>
      </div>
      <div v-if="!visible.length" class="lv-empty">{{ status === 'connecting' ? 'Connecting…' : 'No log lines.' }}</div>
    </div>
  </div>
</template>

<style scoped>
.lv { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
.lv-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; flex-shrink: 0; }
.lv-select { width: auto; max-width: 180px; padding: 5px 8px; font-size: 12px; background: #161d2d; }
.lv-spacer { flex: 1; }
.lv-search { width: 170px; padding: 5px 10px; font-size: 12px; }
.lv-status { width: 8px; height: 8px; border-radius: 50%; background: #64748b; }
.lv-status.live { background: var(--c-success); box-shadow: 0 0 6px var(--c-success); }
.lv-status.connecting { background: var(--c-warn); }
.lv-box {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 10px 12px;
  border-radius: var(--r-md);
  border: 1px solid var(--c-border);
  background: #0b0f17;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.55;
  user-select: text;
}
.lv-line { display: flex; gap: 10px; white-space: pre-wrap; word-break: break-word; }
.lv-time { color: rgba(255, 255, 255, 0.3); flex: none; }
.lv-src { flex: none; font-weight: 600; }
.lv-pipe { color: rgba(255, 255, 255, 0.25); flex: none; }
.lv-text { color: #e2e8f0; min-width: 0; }
.lv-empty { color: var(--c-text-3); padding: 20px 0; text-align: center; font-family: inherit; }
</style>
