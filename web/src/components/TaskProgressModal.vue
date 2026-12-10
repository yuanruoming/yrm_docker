<script setup>
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import Icon from './Icon.vue'
import { useEscape } from '../lib/escape'

// task: { open, title, subtitle, steps: [{ label, state: 'pending'|'active'|'done'|'error' }],
//         running, ok (null|true|false), summary, output }
const props = defineProps({
  task: { type: Object, required: true },
})
const emit = defineEmits(['close'])

const preRef = ref(null)

// ---- Output: shown line by line, like a console ----
// Raw output is parsed into lines; "\r" rewrites the current line, and repeated
// progress lines of one image layer update that layer's line in place.
// While the task runs, new lines are revealed a few at a time so it scrolls smoothly.
const lines = ref([]) // what is on screen
let queue = [] // parsed lines waiting to be shown
let parsedLen = 0 // how much of task.output has been parsed
let partial = '' // text after the last newline
let timer = null

const LAYER_RE = /^\s*([0-9a-f]{12})\s+(.*)$/
const BAR_RE = /\s*\[[=>\s-]*\]\s*/

// "163e… Extracting [=====>   ]  8.8MB/29.7MB" → "163e… Extracting 8.8MB / 29.7MB (30%)"
function tidy(line) {
  if (!BAR_RE.test(line)) return line
  const m = /([\d.]+)\s*([kMG]?B)\s*\/\s*([\d.]+)\s*([kMG]?B)/.exec(line)
  let out = line.replace(BAR_RE, ' ').replace(/\s+/g, ' ').trim()
  if (m) {
    const unit = { B: 1, kB: 1e3, MB: 1e6, GB: 1e9 }
    const pct = Math.min(100, Math.round(((+m[1] * (unit[m[2]] || 1)) / (+m[3] * (unit[m[4]] || 1))) * 100))
    if (Number.isFinite(pct)) out += ` (${pct}%)`
  }
  return out
}

function layerOf(line) {
  const m = LAYER_RE.exec(line)
  return m ? m[1] : ''
}

// Put one finished line on screen (or update its layer's line).
function show(line) {
  const layer = layerOf(line)
  if (layer) {
    for (let k = lines.value.length - 1; k >= 0 && k >= lines.value.length - 40; k--) {
      if (layerOf(lines.value[k]) === layer) {
        lines.value[k] = line
        return
      }
    }
  }
  lines.value.push(line)
}

function parse(text) {
  const out = []
  let cur = partial
  for (const ch of text) {
    if (ch === '\n') { out.push(tidy(cur)); cur = '' }
    else if (ch === '\r') { /* keep the last version of the line */ if (cur) { out.push(tidy(cur)); cur = '' } }
    else cur += ch
  }
  partial = cur
  return out.filter((l) => l !== '')
}

function drain(all) {
  if (!queue.length) return stopTimer()
  // Faster when far behind, but always at least one line per tick.
  const n = all ? queue.length : Math.max(1, Math.ceil(queue.length / 12))
  for (const l of queue.splice(0, n)) show(l)
  scrollDown()
}

function startTimer() {
  if (!timer) timer = setInterval(() => drain(false), 30)
}
function stopTimer() {
  clearInterval(timer)
  timer = null
}

function reset() {
  stopTimer()
  lines.value = []
  queue = []
  parsedLen = 0
  partial = ''
}

function sync() {
  const out = props.task.output || ''
  if (out.length < parsedLen) reset()
  queue.push(...parse(out.slice(parsedLen)))
  parsedLen = out.length
  if (!props.task.running) {
    // Finished (or opened afterwards): show everything at once, including a trailing partial line.
    if (partial) { queue.push(tidy(partial)); partial = '' }
    drain(true)
  } else if (queue.length) {
    startTimer()
  }
}

async function scrollDown() {
  await nextTick()
  if (preRef.value) preRef.value.scrollTop = preRef.value.scrollHeight
}

watch(() => props.task, () => { reset(); sync() }, { immediate: true })
watch(() => [props.task.output, props.task.running], sync)
watch(() => props.task.open, (o) => { if (o) scrollDown() })
onBeforeUnmount(stopTimer)

// Closing while running only hides the window; the task keeps going and reports when done.
function tryClose() {
  emit('close')
}
useEscape(() => props.task.open, tryClose)
</script>

<template>
  <div v-if="task.open" class="tp-backdrop">
    <div class="tp-card">
      <header class="tp-head">
        <div class="tp-heading">
          <h3>{{ task.title }}</h3>
          <p v-if="task.subtitle" class="tp-sub">{{ task.subtitle }}</p>
        </div>
        <button class="tp-x" :title="task.running ? 'Hide (keeps running)' : 'Close'" @click="tryClose">
          <Icon name="x" :size="16" />
        </button>
      </header>

      <ol class="tp-steps">
        <li v-for="(s, i) in task.steps" :key="i" class="tp-step" :class="s.state">
          <span class="tp-mark">
            <span v-if="s.state === 'active'" class="tp-spin"></span>
            <Icon v-else-if="s.state === 'done'" name="check" :size="13" :stroke="2.6" />
            <Icon v-else-if="s.state === 'error'" name="x" :size="13" :stroke="2.6" />
            <span v-else class="tp-num">{{ i + 1 }}</span>
          </span>
          <span class="tp-label">{{ s.label }}</span>
        </li>
      </ol>

      <div v-if="!task.running && task.ok !== null" class="tp-result" :class="task.ok ? 'ok' : 'fail'">
        <Icon :name="task.ok ? 'check' : 'alert'" :size="16" />
        <span>{{ task.summary }}</span>
      </div>

      <div ref="preRef" class="tp-out">
        <div v-if="!lines.length" class="tp-line muted">Starting…</div>
        <div v-for="(l, i) in lines" :key="i" class="tp-line">{{ l }}</div>
      </div>

      <div class="tp-foot">
        <button class="tp-btn" @click="tryClose">
          {{ task.running ? 'Run in Background' : 'Close' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.tp-backdrop {
  position: fixed;
  inset: 0;
  z-index: 85;
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.tp-card {
  width: min(560px, 94vw);
  max-height: 88vh;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 18px 20px;
  border-radius: 20px;
  background: rgba(22, 27, 40, 0.97);
  border: 1px solid rgba(255, 255, 255, 0.16);
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.45);
  color: #f3f6fc;
}
.tp-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.tp-heading h3 { font-size: 15px; font-weight: 600; }
.tp-sub { font-size: 12px; color: rgba(255, 255, 255, 0.55); margin-top: 3px; word-break: break-all; }
.tp-x {
  background: none;
  border: none;
  color: rgba(255, 255, 255, 0.75);
  cursor: pointer;
  padding: 4px;
  border-radius: 8px;
}
.tp-x:hover { background: rgba(255, 255, 255, 0.08); color: #fff; }

.tp-steps { list-style: none; display: flex; flex-direction: column; gap: 10px; }
.tp-step { display: flex; align-items: center; gap: 10px; font-size: 13px; color: rgba(255, 255, 255, 0.5); }
.tp-step.active { color: #fff; font-weight: 500; }
.tp-step.done { color: rgba(255, 255, 255, 0.82); }
.tp-step.error { color: #fca5a5; }
.tp-mark {
  width: 22px;
  height: 22px;
  flex: none;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.14);
}
.tp-step.active .tp-mark { background: rgba(59, 130, 246, 0.2); border-color: rgba(96, 165, 250, 0.5); }
.tp-step.done .tp-mark { background: rgba(34, 197, 94, 0.22); border-color: rgba(74, 222, 128, 0.5); color: #86efac; }
.tp-step.error .tp-mark { background: rgba(239, 68, 68, 0.22); border-color: rgba(248, 113, 113, 0.5); color: #fca5a5; }
.tp-num { font-size: 11px; }
.tp-spin {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  border: 2px solid rgba(147, 197, 253, 0.3);
  border-top-color: #93c5fd;
  animation: tp-rot 0.8s linear infinite;
}
@keyframes tp-rot { to { transform: rotate(360deg); } }

.tp-result {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 12.5px;
  line-height: 1.5;
  white-space: pre-line;
  word-break: break-word;
}
.tp-result .ico { margin-top: 2px; }
.tp-result.ok { background: rgba(34, 197, 94, 0.12); border: 1px solid rgba(74, 222, 128, 0.3); color: #bbf7d0; }
.tp-result.fail { background: rgba(239, 68, 68, 0.12); border: 1px solid rgba(248, 113, 113, 0.3); color: #fecaca; }

.tp-foot { display: flex; align-items: center; justify-content: flex-end; }
.tp-btn {
  padding: 7px 16px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12.5px;
  cursor: pointer;
}
.tp-btn:disabled { opacity: 0.5; cursor: default; }
.tp-out {
  /* fixed height: the window never grows while output streams in */
  height: 260px;
  flex: none;
  overflow: auto;
  margin: 0;
  padding: 12px 14px;
  border-radius: 12px;
  background: #0b0f17;
  border: 1px solid rgba(255, 255, 255, 0.1);
  color: #e2e8f0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-all;
  user-select: text;
}
.tp-line { min-height: 1.55em; }
.tp-line.muted { color: rgba(255, 255, 255, 0.4); }
</style>
