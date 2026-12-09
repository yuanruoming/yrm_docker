<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { useEscape } from '../lib/escape'

const props = defineProps({
  open: Boolean,
  imageUrl: { type: String, default: '' },
  posX: { type: [Number, String], default: 50 },
  posY: { type: [Number, String], default: 50 },
  scale: { type: [Number, String], default: 1 },
})

const emit = defineEmits(['close', 'save'])
useEscape(() => props.open, () => emit('close'))

const state = reactive({
  x: 50,
  y: 50,
  scale: 1,
})

const viewportRatio = ref(16 / 9)
const dragging = ref(false)
let startX = 0
let startY = 0
let baseX = 50
let baseY = 50

watch(() => props.open, (val) => {
  if (val) {
    state.x = Number(props.posX ?? 50)
    state.y = Number(props.posY ?? 50)
    state.scale = Number(props.scale ?? 1)
    if (window.innerWidth > 0 && window.innerHeight > 0) {
      viewportRatio.value = window.innerWidth / window.innerHeight
    }
  }
})

const stageStyle = computed(() => ({
  aspectRatio: String(viewportRatio.value),
}))

const imgStyle = computed(() => ({
  objectPosition: `${state.x}% ${state.y}%`,
  transform: `scale(${state.scale})`,
}))

function onPointerDown(ev) {
  dragging.value = true
  startX = ev.clientX
  startY = ev.clientY
  baseX = state.x
  baseY = state.y
  ev.currentTarget.setPointerCapture(ev.pointerId)
}

function onPointerMove(ev) {
  if (!dragging.value) return
  const dx = ev.clientX - startX
  const dy = ev.clientY - startY
  state.x = Math.max(0, Math.min(100, Math.round(baseX - dx * 0.25)))
  state.y = Math.max(0, Math.min(100, Math.round(baseY - dy * 0.25)))
}

function onPointerUp(ev) {
  dragging.value = false
  if (ev.currentTarget.hasPointerCapture?.(ev.pointerId)) {
    ev.currentTarget.releasePointerCapture(ev.pointerId)
  }
}

function handleSave() {
  emit('save', {
    posX: String(state.x),
    posY: String(state.y),
    scale: String(state.scale),
  })
}
</script>

<template>
  <div v-if="open" class="frame-backdrop">
    <div class="frame-card">
      <div class="frame-head">
        <h3>Adjust Wallpaper</h3>
        <button class="close-x" @click="emit('close')">×</button>
      </div>

      <div
        class="frame-stage"
        :class="{ dragging }"
        :style="stageStyle"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
      >
        <img :src="imageUrl" :style="imgStyle" draggable="false" alt="" />
      </div>

      <div class="zoom-row">
        <span>Zoom</span>
        <input type="range" min="1" max="1.6" step="0.02" v-model.number="state.scale" />
        <span class="zoom-val">{{ Math.round(state.scale * 100) }}%</span>
      </div>

      <div class="frame-actions">
        <button class="btn" @click="state.x = 50; state.y = 50; state.scale = 1">Reset</button>
        <div class="spacer"></div>
        <button class="btn" @click="emit('close')">Cancel</button>
        <button class="btn primary" @click="handleSave">Done</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.frame-backdrop {
  position: fixed;
  inset: 0;
  z-index: 75;
  background: rgba(0, 0, 0, 0.62);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.frame-card {
  width: min(620px, 95vw);
  background: rgba(20, 25, 38, 0.96);
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 20px;
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  color: #f3f6fc;
}
.frame-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.frame-head h3 { font-size: 15px; font-weight: 600; }
.close-x {
  background: none;
  border: none;
  color: #fff;
  font-size: 22px;
  cursor: pointer;
  line-height: 1;
}
.frame-stage {
  width: 100%;
  max-height: 62vh;
  margin: 0 auto;
  overflow: hidden;
  border: 2px solid rgba(255, 255, 255, 0.24);
  border-radius: 12px;
  cursor: grab;
  user-select: none;
  touch-action: none;
  background: #0b101b;
}
.frame-stage.dragging { cursor: grabbing; }
.frame-stage img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  pointer-events: none;
}
.zoom-row {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.8);
}
.zoom-row input {
  flex: 1;
  accent-color: #3b82f6;
}
.zoom-val {
  width: 42px;
  text-align: right;
}
.frame-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.spacer { flex: 1; }
.btn {
  padding: 8px 14px;
  border-radius: 10px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.btn.primary { background: #3b82f6; border-color: #60a5fa; }
</style>
