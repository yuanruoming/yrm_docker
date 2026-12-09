<script setup>
import { nextTick, ref, watch } from 'vue'
import Icon from './Icon.vue'

// task: { open, title, subtitle, steps: [{ label, state: 'pending'|'active'|'done'|'error' }],
//         running, ok (null|true|false), summary, output }
const props = defineProps({
  task: { type: Object, required: true },
})
const emit = defineEmits(['close'])

const showDetails = ref(false)
const preRef = ref(null)

watch(() => props.task.open, (open) => {
  if (open) showDetails.value = false
})

// Open the raw output automatically when something went wrong.
watch(() => props.task.ok, (ok) => {
  if (ok === false) showDetails.value = true
})

watch(() => [props.task.output, showDetails.value], async () => {
  await nextTick()
  if (preRef.value) preRef.value.scrollTop = preRef.value.scrollHeight
})

function tryClose() {
  if (!props.task.running) emit('close')
}
</script>

<template>
  <div v-if="task.open" class="tp-backdrop" @click.self="tryClose">
    <div class="tp-card" :class="{ wide: showDetails }">
      <header class="tp-head">
        <div class="tp-heading">
          <h3>{{ task.title }}</h3>
          <p v-if="task.subtitle" class="tp-sub">{{ task.subtitle }}</p>
        </div>
        <button class="tp-x" :disabled="task.running" title="Close" @click="tryClose">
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

      <div class="tp-foot">
        <button class="tp-link" @click="showDetails = !showDetails">
          <Icon name="chevron" :size="14" :class="{ flip: showDetails }" />
          {{ showDetails ? 'Hide details' : 'Show details' }}
        </button>
        <button class="tp-btn" :disabled="task.running" @click="tryClose">
          {{ task.running ? 'Working…' : 'Close' }}
        </button>
      </div>

      <pre v-if="showDetails" ref="preRef" class="tp-out">{{ task.output || 'Starting…' }}</pre>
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
  width: min(440px, 94vw);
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
  transition: width 0.15s ease;
}
.tp-card.wide { width: min(720px, 94vw); }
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
.tp-x:hover:not(:disabled) { background: rgba(255, 255, 255, 0.08); color: #fff; }
.tp-x:disabled { opacity: 0.3; cursor: default; }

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

.tp-foot { display: flex; align-items: center; justify-content: space-between; }
.tp-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  background: none;
  border: none;
  color: rgba(255, 255, 255, 0.6);
  font-size: 12px;
  cursor: pointer;
  padding: 0;
}
.tp-link:hover { color: #fff; }
.tp-link .flip { transform: rotate(180deg); }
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
  flex: 1;
  min-height: 160px;
  max-height: 340px;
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
}
</style>
