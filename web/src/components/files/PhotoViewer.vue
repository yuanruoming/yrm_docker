<script setup>
// Full-window photo viewer: the thumbnail first, then the original. ← → Home End,
// wheel or double click to zoom, drag to move, Esc to close.
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { pictureUrl } from '../../lib/files'
import { clampPan, fitSize, zoomAt } from '../../lib/photo'
import ViewerFrame from './ViewerFrame.vue'
import CannotShow from './CannotShow.vue'
import { viewer } from './viewer'

const item = computed(() => (viewer.kind === 'photo' ? viewer.list[viewer.index] : null))
const shown = shallowRef(null) // { item, width, height }; the last picture stays until the next one is known
const fullUrl = ref('')
const loaded = ref(false)
const failed = ref(false)

const stage = ref(null)
const area = reactive({ w: 0, h: 0 })
const view = reactive({ scale: 1, x: 0, y: 0 })
const box = computed(() => (shown.value ? fitSize(shown.value, area) : { w: 0, h: 0 }))
const natural = computed(() => (shown.value && box.value.w ? shown.value.width / box.value.w : 1)) // scale of 100%
const maxScale = computed(() => Math.max(4, natural.value * 4))

// ---- Loading ----
const sizes = new Map() // path → promise of { width, height }
const ahead = new Map() // path → Image, kept so the browser has it ready

function sizeOf(it) {
  if (!sizes.has(it.path)) {
    const p = apiFetch(pictureUrl('picture', it))
    sizes.set(it.path, p)
    p.catch(() => sizes.delete(it.path))
  }
  return sizes.get(it.path)
}

function preload() {
  const near = [1, -1, 2].map((d) => viewer.list[viewer.index + d]).filter(Boolean)
  for (const [path, img] of ahead) {
    if (path === item.value?.path || near.some((n) => n.path === path)) continue
    img.src = '' // stops the download
    ahead.delete(path)
  }
  for (const n of near) {
    if (ahead.has(n.path)) continue
    sizeOf(n).catch(() => {})
    const img = new Image()
    img.src = pictureUrl('view', n)
    ahead.set(n.path, img)
  }
}

let timer = 0
watch(item, async (it) => {
  clearTimeout(timer)
  if (!it) return forget()
  let size = null
  try {
    size = await sizeOf(it)
  } catch { /* shown as failed */ }
  if (item.value !== it) return
  Object.assign(view, { scale: 1, x: 0, y: 0 })
  shown.value = { item: it, ...(size || { width: 0, height: 0 }) }
  failed.value = !size
  loaded.value = false
  fullUrl.value = ''
  if (!size) return preload()
  // Running through many photos with the arrow key loads only the thumbnails.
  timer = setTimeout(() => { fullUrl.value = pictureUrl('view', it) }, ahead.has(it.path) ? 0 : 150)
}, { immediate: true })

function onLoaded() {
  loaded.value = true
  preload()
}
function onFailed() {
  failed.value = true
  preload()
}

const observer = new ResizeObserver(([entry]) => {
  Object.assign(area, { w: entry.contentRect.width, h: entry.contentRect.height })
  Object.assign(view, clampPan(view, box.value, area))
})
watch(stage, (el, old) => {
  if (old) observer.unobserve(old)
  if (el) observer.observe(el)
})

function forget() {
  shown.value = null
  fullUrl.value = ''
  sizes.clear()
  for (const img of ahead.values()) img.src = ''
  ahead.clear()
}

const canGo = (by) => !!viewer.list[viewer.index + by]
function go(by) {
  if (canGo(by)) viewer.index += by
}

const keys = (e) => ({
  ArrowLeft: () => go(-1),
  ArrowRight: () => go(1),
  Home: () => { viewer.index = 0 },
  End: () => { viewer.index = viewer.list.length - 1 },
  '+': () => zoom(1.4),
  '=': () => zoom(1.4),
  '-': () => zoom(1 / 1.4),
}[e.key])
onUnmounted(() => observer.disconnect())

// ---- Zoom and move ----
const fromCenter = (e) => {
  const r = stage.value.getBoundingClientRect()
  return { x: e.clientX - r.left - r.width / 2, y: e.clientY - r.top - r.height / 2 }
}
function zoomTo(scale, at = { x: 0, y: 0 }) {
  const next = zoomAt(view, Math.min(maxScale.value, Math.max(1, scale)), at)
  Object.assign(view, next, clampPan(next, box.value, area))
}
const zoom = (by, at) => zoomTo(view.scale * by, at)
const onWheel = (e) => zoom(Math.exp(-Math.max(-200, Math.min(200, e.deltaY)) * 0.0018), fromCenter(e))
const onDouble = (e) => zoomTo(view.scale > 1 ? 1 : natural.value > 1.05 ? natural.value : 2, fromCenter(e))

const drag = ref(null)
function onDown(e) {
  if (e.button !== 0 || view.scale <= 1) return
  e.currentTarget.setPointerCapture(e.pointerId)
  drag.value = { x: e.clientX - view.x, y: e.clientY - view.y }
}
function onMove(e) {
  if (!drag.value) return
  Object.assign(view, clampPan({ scale: view.scale, x: e.clientX - drag.value.x, y: e.clientY - drag.value.y }, box.value, area))
}

const boxStyle = computed(() => ({
  width: `${box.value.w}px`,
  height: `${box.value.h}px`,
  transform: `translate(${view.x}px, ${view.y}px) scale(${view.scale})`,
}))
</script>

<template>
  <ViewerFrame kind="photo" :keys="keys">
    <div
      ref="stage"
      class="pv-stage"
      :class="{ zoomed: view.scale > 1, dragging: drag }"
      @wheel.prevent="onWheel"
      @dblclick="onDouble"
      @pointerdown="onDown"
      @pointermove="onMove"
      @pointerup="drag = null"
      @pointercancel="drag = null"
    >
      <CannotShow v-if="failed && item" :item="item" icon="image" text="This picture cannot be shown here." />
      <div v-else-if="shown" :key="shown.item.path" class="pv-box" :style="boxStyle">
        <img v-if="!loaded" :src="pictureUrl('thumb', shown.item)" alt="" draggable="false" @error="(e) => (e.target.style.display = 'none')" />
        <img v-if="fullUrl" v-show="loaded" :src="fullUrl" :alt="shown.item.name" draggable="false" @load="onLoaded" @error="onFailed" />
      </div>
    </div>
    <button v-if="canGo(-1)" class="pv-go prev" tabindex="-1" @click="go(-1)"><Icon name="chevron" :size="24" /></button>
    <button v-if="canGo(1)" class="pv-go next" tabindex="-1" @click="go(1)"><Icon name="chevron" :size="24" /></button>
  </ViewerFrame>
</template>

<style scoped>
.pv-stage { flex: 1; min-height: 0; margin-bottom: 14px; display: grid; place-items: center; overflow: hidden; touch-action: none; }
.pv-stage.zoomed { cursor: grab; }
.pv-stage.dragging { cursor: grabbing; }
.pv-box { position: relative; flex: none; }
.pv-box img { position: absolute; inset: 0; width: 100%; height: 100%; }
.pv-go {
  position: absolute;
  top: 50%;
  width: 46px;
  height: 46px;
  margin-top: -10px;
  display: grid;
  place-items: center;
  border: none;
  border-radius: 50%;
  background: rgba(20, 25, 38, 0.6);
  color: #fff;
  opacity: 0.55;
  cursor: pointer;
}
.pv-go:hover { opacity: 1; background: rgba(40, 48, 66, 0.9); }
.pv-go.prev { left: 18px; }
.pv-go.next { right: 18px; }
.prev .ico { transform: rotate(90deg); }
.next .ico { transform: rotate(-90deg); }
</style>
