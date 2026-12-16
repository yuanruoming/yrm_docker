<script setup>
// Full-window photo viewer: the thumbnail first, then the original. ← → Home End,
// wheel or double click to zoom, drag to move, Esc to close.
import { computed, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import Icon from '../Icon.vue'
import { apiFetch } from '../../lib/api'
import { useEscape } from '../../lib/escape'
import { pictureUrl } from '../../lib/files'
import { clampPan, fitSize, zoomAt } from '../../lib/photo'
import { viewer } from './viewer'
import { download, reveal, select } from './useFiles'

const item = computed(() => viewer.list[viewer.index])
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
watch(() => viewer.open && item.value, async (it) => {
  clearTimeout(timer)
  if (!it) return
  let size = null
  try {
    size = await sizeOf(it)
  } catch { /* shown as failed */ }
  if (!viewer.open || item.value !== it) return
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

// ---- Open / close ----
const observer = new ResizeObserver(([entry]) => {
  Object.assign(area, { w: entry.contentRect.width, h: entry.contentRect.height })
  Object.assign(view, clampPan(view, box.value, area))
})
watch(stage, (el, old) => {
  if (old) observer.unobserve(old)
  if (el) observer.observe(el)
})

function close() {
  // The list continues at the photo you were looking at.
  if (item.value) {
    select(item.value)
    reveal.value = { path: item.value.path }
  }
  viewer.open = false
  shown.value = null
  fullUrl.value = ''
  sizes.clear()
  for (const img of ahead.values()) img.src = ''
  ahead.clear()
}
useEscape(() => viewer.open, close)

const canGo = (by) => !!viewer.list[viewer.index + by]
function go(by) {
  if (canGo(by)) viewer.index += by
}

// Capture: the file list behind has the focus and uses the same keys.
function onKey(e) {
  if (e.key === 'Escape' || e.altKey || e.ctrlKey || e.metaKey) return
  const run = {
    ArrowLeft: () => go(-1),
    ArrowRight: () => go(1),
    Home: () => { viewer.index = 0 },
    End: () => { viewer.index = viewer.list.length - 1 },
    '+': () => zoom(1.4),
    '=': () => zoom(1.4),
    '-': () => zoom(1 / 1.4),
  }[e.key]
  e.stopPropagation()
  if (!run) return
  e.preventDefault()
  run()
}
watch(() => viewer.open, (on) => window[on ? 'addEventListener' : 'removeEventListener']('keydown', onKey, true), { immediate: true })
onUnmounted(() => {
  window.removeEventListener('keydown', onKey, true)
  observer.disconnect()
})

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
  <Teleport to="body">
    <Transition name="pv">
      <div v-if="viewer.open" class="pv" role="dialog" aria-modal="true">
        <header class="pv-head">
          <span class="pv-name">{{ item?.name }}</span>
          <span class="pv-dim">{{ viewer.index + 1 }} / {{ viewer.list.length }}</span>
          <span class="pv-space"></span>
          <button class="icon-btn" @click="download([item])"><Icon name="pull" :size="16" /></button>
          <button class="icon-btn" @click="close"><Icon name="x" :size="18" /></button>
        </header>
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
          <div v-if="failed" class="pv-failed">
            <Icon name="image" :size="40" :stroke="1.4" />
            <p>This picture cannot be shown here.</p>
            <button class="btn" @click="download([item])"><Icon name="pull" :size="14" /><span>Download</span></button>
          </div>
          <div v-else-if="shown" :key="shown.item.path" class="pv-box" :style="boxStyle">
            <img v-if="!loaded" :src="pictureUrl('thumb', shown.item)" alt="" draggable="false" @error="(e) => (e.target.style.display = 'none')" />
            <img v-if="fullUrl" v-show="loaded" :src="fullUrl" :alt="shown.item.name" draggable="false" @load="onLoaded" @error="onFailed" />
          </div>
        </div>
        <button v-if="canGo(-1)" class="pv-go prev" @click="go(-1)"><Icon name="chevron" :size="24" /></button>
        <button v-if="canGo(1)" class="pv-go next" @click="go(1)"><Icon name="chevron" :size="24" /></button>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* Above windows and the transfer card, below confirmations and toasts. */
.pv { position: fixed; inset: 0; z-index: 72; display: flex; flex-direction: column; background: #06080d; color: var(--c-text); }
.pv-head { flex: none; display: flex; align-items: center; gap: 12px; height: 52px; padding: 0 14px 0 20px; }
.pv-name { min-width: 0; font-size: var(--fs-md); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pv-dim { flex: none; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.pv-space { flex: 1; }
.pv-head .icon-btn { flex: none; }
.pv-stage { flex: 1; min-height: 0; margin-bottom: 14px; display: grid; place-items: center; overflow: hidden; touch-action: none; }
.pv-stage.zoomed { cursor: grab; }
.pv-stage.dragging { cursor: grabbing; }
.pv-box { position: relative; flex: none; }
.pv-box img { position: absolute; inset: 0; width: 100%; height: 100%; }
.pv-failed { display: flex; flex-direction: column; align-items: center; gap: 14px; color: var(--c-text-3); font-size: var(--fs-md); }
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
.pv-enter-active, .pv-leave-active { transition: opacity 0.14s ease; }
.pv-enter-from, .pv-leave-to { opacity: 0; }
</style>
