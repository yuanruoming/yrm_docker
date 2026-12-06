<script setup>
import { nextTick, ref, watch } from 'vue'

const props = defineProps({
  open: Boolean,
  title: { type: String, default: 'Compose Output' },
  output: { type: String, default: '' },
  running: Boolean,
})

const emit = defineEmits(['close'])
const preRef = ref(null)

watch(() => props.output, async () => {
  await nextTick()
  if (preRef.value) {
    preRef.value.scrollTop = preRef.value.scrollHeight
  }
})
</script>

<template>
  <div v-if="open" class="out-backdrop" @click.self="!running && emit('close')">
    <div class="out-panel">
      <header class="out-head">
        <span>{{ title }} <em v-if="running" class="running-tag">running...</em></span>
        <button class="close-x" :disabled="running" @click="emit('close')">×</button>
      </header>
      <pre ref="preRef" class="out-body">{{ output || 'Starting...' }}</pre>
    </div>
  </div>
</template>

<style scoped>
.out-backdrop {
  position: fixed;
  inset: 0;
  z-index: 85;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(4px);
  display: flex;
  justify-content: flex-end;
}
.out-panel {
  width: min(720px, 95vw);
  height: 100%;
  background: #0b0f17;
  border-left: 1px solid rgba(255, 255, 255, 0.14);
  display: flex;
  flex-direction: column;
  color: #e2e8f0;
}
.out-head {
  padding: 12px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 13px;
  font-weight: 600;
}
.running-tag {
  font-style: normal;
  font-size: 11px;
  margin-left: 8px;
  color: #60a5fa;
}
.close-x {
  background: none;
  border: none;
  color: #fff;
  font-size: 22px;
  cursor: pointer;
  line-height: 1;
}
.close-x:disabled { opacity: 0.3; cursor: default; }
.out-body {
  flex: 1;
  overflow: auto;
  padding: 14px 16px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
