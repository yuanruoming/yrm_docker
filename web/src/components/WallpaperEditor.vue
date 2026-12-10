<script setup>
import { computed, reactive, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import Icon from './Icon.vue'
import { DEFAULT_FRAME, frameOf, frameStyle, wallpaperName } from '../lib/wallpaper'

// Frame every wallpaper in one go: drag to move, zoom and dim per photo, ‹ › to go to
// the next one. Changes are kept per photo and saved together; Cancel drops them all.
const props = defineProps({
  open: Boolean,
  wallpapers: { type: Array, default: () => [] },
  start: { type: String, default: '' },
  settings: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['close', 'save'])

const index = ref(0)
const drafts = reactive({}) // file name → frame being edited
const ratio = ref(16 / 9)

watch(() => props.open, (on) => {
  if (!on) return
  for (const k of Object.keys(drafts)) delete drafts[k]
  index.value = Math.max(0, props.wallpapers.indexOf(props.start))
  if (window.innerWidth > 0 && window.innerHeight > 0) ratio.value = window.innerWidth / window.innerHeight
})

const url = computed(() => props.wallpapers[index.value] || '')
const frame = computed(() => drafts[wallpaperName(url.value)] || frameOf(props.settings, url.value))
const changed = computed(() => Object.keys(drafts).length > 0)

// The first change to a photo starts its draft.
function set(patch) {
  const name = wallpaperName(url.value)
  drafts[name] = { ...frame.value, ...patch }
}

function go(step) {
  const n = props.wallpapers.length
  if (n) index.value = (index.value + step + n) % n
}

// ---- drag ----
const stage = ref(null)
const dragging = ref(false)
let start = null

function down(ev) {
  dragging.value = true
  start = { px: ev.clientX, py: ev.clientY, x: frame.value.x, y: frame.value.y }
  ev.currentTarget.setPointerCapture(ev.pointerId)
}

function move(ev) {
  if (!dragging.value || !stage.value) return
  const r = stage.value.getBoundingClientRect()
  // Dragging the picture right shows more of its left side.
  const k = 100 / Math.max(1, frame.value.scale)
  set({
    x: clamp(start.x - ((ev.clientX - start.px) / r.width) * k),
    y: clamp(start.y - ((ev.clientY - start.py) / r.height) * k),
  })
}

function up() {
  dragging.value = false
}

const clamp = (v) => Math.round(Math.max(0, Math.min(100, v)) * 10) / 10

function reset() {
  set({ ...DEFAULT_FRAME })
}

function save() {
  const out = {}
  for (const [name, f] of Object.entries(drafts)) out[name] = { x: f.x, y: f.y, scale: Number(f.scale), dim: Number(f.dim) }
  emit('save', out)
}
</script>

<template>
  <BaseModal :open="open" title="Adjust Wallpaper" :width="760" @close="emit('close')">
    <div class="we">
      <div class="we-stage-row">
        <button v-if="wallpapers.length > 1" class="we-nav" @click="go(-1)"><Icon name="chevron" :size="18" class="left" /></button>
        <div
          ref="stage"
          class="we-stage"
          :class="{ dragging }"
          :style="{ aspectRatio: String(ratio) }"
          @pointerdown="down"
          @pointermove="move"
          @pointerup="up"
          @pointercancel="up"
        >
          <img :key="url" :src="url" :style="frameStyle(frame)" draggable="false" alt="" />
          <div class="we-dim" :style="{ opacity: frame.dim }"></div>
        </div>
        <button v-if="wallpapers.length > 1" class="we-nav" @click="go(1)"><Icon name="chevron" :size="18" class="right" /></button>
      </div>

      <div class="we-controls">
        <label class="we-slider">
          <span>Zoom</span>
          <input :value="frame.scale" type="range" min="1" max="2" step="0.02" @input="set({ scale: Number($event.target.value) })" />
          <em>{{ Math.round(frame.scale * 100) }}%</em>
        </label>
        <label class="we-slider">
          <span>Dim</span>
          <input :value="frame.dim" type="range" min="0" max="0.7" step="0.05" @input="set({ dim: Number($event.target.value) })" />
          <em>{{ Math.round(frame.dim * 100) }}%</em>
        </label>
      </div>
    </div>
    <template #footer>
      <button class="btn" @click="reset">Reset</button>
      <span class="we-count">{{ wallpapers.length > 1 ? `${index + 1} / ${wallpapers.length}` : '' }}</span>
      <button class="btn" @click="emit('close')">Cancel</button>
      <button class="btn primary" :disabled="!changed" @click="save">Save</button>
    </template>
  </BaseModal>
</template>

<style scoped>
.we { display: flex; flex-direction: column; gap: 14px; }
.we-stage-row { display: flex; align-items: center; gap: 8px; }
.we-stage {
  position: relative;
  flex: 1;
  min-width: 0;
  max-height: 56vh;
  overflow: hidden;
  border-radius: var(--r-md);
  border: 1px solid var(--c-border);
  background: #0b101b;
  cursor: grab;
  touch-action: none;
  user-select: none;
}
.we-stage.dragging { cursor: grabbing; }
.we-stage img { width: 100%; height: 100%; object-fit: cover; pointer-events: none; display: block; }
.we-dim { position: absolute; inset: 0; background: #000; pointer-events: none; }
.we-nav {
  flex: none;
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  color: var(--c-text-2);
  background: var(--c-surface);
  border: 1px solid var(--c-border);
  cursor: pointer;
}
.we-nav:hover { color: var(--c-text); background: var(--c-hover); }
.we-nav .left { transform: rotate(90deg); }
.we-nav .right { transform: rotate(-90deg); }
.we-controls { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; padding: 0 40px; }
.we-slider { display: flex; align-items: center; gap: 10px; font-size: var(--fs-sm); color: var(--c-text-2); }
.we-slider input { flex: 1; accent-color: var(--c-accent); }
.we-slider em { width: 40px; text-align: right; font-style: normal; color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.we-count { flex: 1; text-align: center; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }
</style>
