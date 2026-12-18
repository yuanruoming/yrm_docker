<script setup>
import { computed, nextTick, onUnmounted, ref, shallowRef, watch } from 'vue'
import ActionMenu from '../ActionMenu.vue'
import { copyText } from '../../lib/clipboard'
import { isPhone, onScreen } from '../../lib/phone'
import { appendCache, cachedLines, lastKey, parseLogLine, sinceParam } from './logCache'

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

const lines = shallowRef([]) // { t, seq, src, text }, ordered by time
const filter = ref(props.initialFilter) // '' = all sources
const search = ref('')
const follow = ref(true)
const boxRef = ref(null)
const states = ref({}) // id -> 'connecting' | 'live' | 'closed'
const ready = ref(false) // first batch shown (no line-by-line filling while history arrives)

let sockets = []
let seq = 0
let pending = [] // entries received but not rendered yet
let flushTimer = 0
let firstTimer = 0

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
  if (!filter.value && !q) return lines.value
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

const byTime = (a, b) => a.t - b.t || a.seq - b.seq

async function scrollToEnd() {
  if (!follow.value) return
  await nextTick()
  if (boxRef.value) boxRef.value.scrollTop = boxRef.value.scrollHeight
}

// Render everything received since the last flush in one go.
function flush() {
  flushTimer = 0
  if (!pending.length) return
  const batch = pending
  pending = []
  let next
  const last = lines.value[lines.value.length - 1]
  batch.sort(byTime)
  if (!last || batch[0].t >= last.t) next = lines.value.concat(batch)
  else next = lines.value.concat(batch).sort(byTime) // history of several containers interleaves
  if (next.length > MAX_LINES) next = next.slice(next.length - MAX_LINES)
  lines.value = next
  scrollToEnd()
}

function scheduleFlush() {
  if (!ready.value || flushTimer) return
  flushTimer = setTimeout(flush, 80)
}

// The first batch waits until the history burst has arrived (short quiet gap or a cap),
// then appears at once, already scrolled to the bottom.
function settleFirst() {
  clearTimeout(firstTimer)
  firstTimer = setTimeout(markReady, 150)
}

function markReady() {
  clearTimeout(firstTimer)
  if (ready.value) return
  ready.value = true
  flush()
}

function connectOne(src) {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const since = lastKey(src.id)
  const query = since ? `since=${sinceParam(since)}` : `tail=${TAIL}`
  const ws = new WebSocket(`${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(src.id)}/logs?${query}`)
  let rest = ''
  let after = since // skip lines we already have (since is inclusive)
  states.value = { ...states.value, [src.id]: 'connecting' }
  ws.onopen = () => { states.value = { ...states.value, [src.id]: 'live' } }
  ws.onclose = () => {
    states.value = { ...states.value, [src.id]: 'closed' }
    if (!ready.value && !sockets.some((s) => s.readyState === WebSocket.OPEN)) markReady()
  }
  ws.onmessage = async (ev) => {
    const text = typeof ev.data === 'string' ? ev.data : await ev.data.text()
    const parts = (rest + text.replace(/\r\n/g, '\n')).split('\n')
    rest = parts.pop() // incomplete last line waits for the next chunk
    const fresh = []
    for (const raw of parts) {
      const e = parseLogLine(raw)
      if (after && e.key && e.key <= after) continue
      fresh.push(e)
    }
    if (!fresh.length) return
    after = ''
    appendCache(src.id, fresh)
    for (const e of fresh) pending.push({ t: e.t, seq: seq++, src: src.id, text: e.text })
    if (ready.value) scheduleFlush()
    else settleFirst()
  }
  return ws
}

function connect() {
  disconnect()
  states.value = {}
  pending = []
  // Cached lines first: they show immediately.
  const merged = []
  for (const src of props.sources) {
    for (const l of cachedLines(src.id)) merged.push({ t: l.t, seq: seq++, src: src.id, text: l.text })
  }
  merged.sort(byTime)
  lines.value = merged.length > MAX_LINES ? merged.slice(merged.length - MAX_LINES) : merged
  const allCached = props.sources.every((s) => lastKey(s.id))
  ready.value = allCached
  if (!allCached) firstTimer = setTimeout(markReady, 1200) // cap the wait
  follow.value = true
  scrollToEnd()
  sockets = props.sources.map(connectOne)
}

function disconnect() {
  clearTimeout(flushTimer)
  clearTimeout(firstTimer)
  flushTimer = 0
  for (const ws of sockets) {
    ws.onclose = null
    ws.close()
  }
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
  copyText(visibleText(false))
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

watch(() => [props.active && onScreen.value, sourceKey.value], ([on]) => {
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
      <select v-if="multi" v-model="filter" class="text-in lv-select">
        <option value="">All services</option>
        <option v-for="s in sources" :key="s.id" :value="s.id">{{ s.label }}</option>
      </select>
      <input v-model="search" class="text-in lv-search" placeholder="Filter lines…" />
      <span class="lv-status" :class="status"></span>
      <button class="btn small" :class="{ primary: follow }" @click="follow = !follow; scrollToEnd()">Follow</button>
      <ActionMenu v-if="isPhone" :items="[{ label: 'Copy', icon: 'copy', action: copyVisible }, { label: 'Download', icon: 'pull', action: downloadVisible }]" />
      <template v-else>
        <button class="btn small" @click="copyVisible">Copy</button>
        <button class="btn small" @click="downloadVisible">Download</button>
      </template>
    </div>
    <div ref="boxRef" class="lv-box selectable" @scroll="onScroll">
      <div v-for="l in visible" :key="l.seq" class="lv-line">
        <span class="lv-time">{{ fmtTime(l.t) }}</span>
        <span v-if="multi" class="lv-src" :style="{ color: colorOf(l.src), minWidth: labelWidth + 'ch' }">{{ labelOf(l.src) }}</span>
        <span v-if="multi" class="lv-pipe">|</span>
        <span class="lv-text">{{ l.text }}</span>
      </div>
      <div v-if="ready && !visible.length" class="lv-empty">No log lines.</div>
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
/* Long lines get the full width instead of a column next to the time. */
.phone .lv-spacer { display: none; }
.phone .lv-box { border: none; border-radius: 0; margin: 0 -14px; }
.phone .lv-search, .phone .lv-select { flex: 1; min-width: 0; height: 38px; }
.phone .lv-line { display: block; }
.phone .lv-line span { margin-right: 8px; }
.lv-empty { color: var(--c-text-3); padding: 20px 0; text-align: center; font-family: inherit; }
</style>
