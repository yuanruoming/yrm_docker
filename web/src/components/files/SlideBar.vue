<script setup>
// Slider of the players: position and volume. Values from 0 to 1.
import { computed, ref } from 'vue'

const props = defineProps({
  value: { type: Number, required: true },
  buffered: { type: Number, default: 0 },
  label: { type: Function, default: null }, // text above the mouse
  live: Boolean, // reports while dragging, not only at the end
})
const emit = defineEmits(['change'])

const el = ref(null)
const hover = ref(-1)
const dragging = ref(-1)
const shown = computed(() => (dragging.value >= 0 ? dragging.value : props.value))

function at(e) {
  const r = el.value.getBoundingClientRect()
  return Math.min(1, Math.max(0, (e.clientX - r.left) / r.width))
}
function onMove(e) {
  hover.value = at(e)
  if (dragging.value < 0) return
  dragging.value = hover.value
  if (props.live) emit('change', dragging.value)
}
function onDown(e) {
  if (e.button !== 0) return
  el.value.setPointerCapture(e.pointerId)
  dragging.value = 0
  onMove(e)
}
function onUp() {
  if (dragging.value >= 0 && !props.live) emit('change', dragging.value)
  dragging.value = -1
}
</script>

<template>
  <div
    ref="el"
    class="sb"
    :class="{ dragging: dragging >= 0 }"
    @pointerdown="onDown"
    @pointermove="onMove"
    @pointerup="onUp"
    @pointercancel="dragging = -1"
    @pointerleave="hover = -1"
  >
    <div class="sb-track">
      <i class="sb-buffer" :style="{ width: `${buffered * 100}%` }"></i>
      <i class="sb-fill" :style="{ width: `${shown * 100}%` }"></i>
    </div>
    <i class="sb-knob" :style="{ left: `${shown * 100}%` }"></i>
    <span v-if="label && hover >= 0" class="sb-label" :style="{ left: `${hover * 100}%` }">{{ label(hover) }}</span>
  </div>
</template>

<style scoped>
.sb { position: relative; height: 18px; display: flex; align-items: center; cursor: pointer; touch-action: none; }
.sb-track { position: relative; width: 100%; height: 4px; border-radius: 99px; background: rgba(255, 255, 255, 0.18); overflow: hidden; transition: height 0.12s ease; }
.sb:hover .sb-track, .sb.dragging .sb-track { height: 6px; }
.sb-track i { position: absolute; inset: 0 auto 0 0; border-radius: inherit; }
.sb-buffer { background: rgba(255, 255, 255, 0.25); }
.sb-fill { background: var(--c-accent); }
.sb-knob { position: absolute; width: 12px; height: 12px; margin-left: -6px; border-radius: 50%; background: #fff; transform: scale(0); transition: transform 0.12s ease; pointer-events: none; }
.sb:hover .sb-knob, .sb.dragging .sb-knob { transform: none; }
.sb-label {
  position: absolute;
  bottom: 22px;
  transform: translateX(-50%);
  padding: 3px 8px;
  border: 1px solid var(--c-border);
  border-radius: 6px;
  background: var(--c-dialog);
  color: var(--c-text);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  pointer-events: none;
}
</style>
