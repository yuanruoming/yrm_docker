<script setup>
// Window of the photo, video and PDF viewers: title bar, Esc, keyboard.
import { computed, onUnmounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { useEscape } from '../../lib/escape'
import { isPhone } from '../../lib/phone'
import { maximized, viewer } from './viewer'
import { download, reveal, select } from './useFiles'

const props = defineProps({
  kind: { type: String, required: true },
  keys: { type: Function, default: () => null }, // (event) => action or null
  count: { type: String, default: null }, // replaces the position in the folder
  beforeClose: { type: Function, default: null }, // resolves to false to stay open
  overlay: Boolean, // the title bar lies on the content
  idle: Boolean, // hides the title bar and the mouse
})
const root = ref(null)
defineExpose({ root })

const open = computed(() => viewer.kind === props.kind)
const item = computed(() => viewer.list[viewer.index])
const note = computed(() => props.count ?? (viewer.list.length > 1 ? `${viewer.index + 1} / ${viewer.list.length}` : ''))

const full = ref(false)
const onFull = () => { full.value = !!document.fullscreenElement }
document.addEventListener('fullscreenchange', onFull)
function toggleSize() {
  if (!full.value) maximized.value = !maximized.value
}

async function close() {
  if (props.beforeClose && !(await props.beforeClose())) return
  if (document.fullscreenElement) document.exitFullscreen()
  // The list continues at the file you were looking at.
  if (item.value) {
    select(item.value)
    reveal.value = { path: item.value.path }
  }
  viewer.kind = ''
}
useEscape(() => open.value, () => (document.fullscreenElement ? document.exitFullscreen() : close()))

// Capture: the file list behind has the focus and uses the same keys.
function onKey(e) {
  if (e.key === 'Escape' || e.altKey || e.ctrlKey || e.metaKey) return
  e.stopPropagation()
  const run = props.keys(e)
  if (!run) return
  e.preventDefault()
  run()
}
watch(open, (on) => window[on ? 'addEventListener' : 'removeEventListener']('keydown', onKey, true), { immediate: true })
onUnmounted(() => {
  window.removeEventListener('keydown', onKey, true)
  document.removeEventListener('fullscreenchange', onFull)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="vf">
      <div v-if="open" class="vf" :class="{ maximized }">
        <div ref="root" class="vf-win" :class="{ overlay, idle }" role="dialog" aria-modal="true">
          <header class="vf-head" @dblclick.self="toggleSize">
            <span class="vf-name" @dblclick="toggleSize">{{ item?.name }}</span>
            <span class="vf-dim" @dblclick="toggleSize">{{ note }}</span>
            <span class="vf-space" @dblclick="toggleSize"></span>
            <slot name="actions" />
            <button class="icon-btn" tabindex="-1" @click="download([item])"><Icon name="pull" :size="16" /></button>
            <span class="vf-sep"></span>
            <button v-if="!full && !isPhone" class="icon-btn" tabindex="-1" @click="toggleSize"><Icon :name="maximized ? 'restore' : 'maximize'" :size="15" :stroke="1.8" /></button>
            <button class="icon-btn" tabindex="-1" @click="close"><Icon name="x" :size="18" /></button>
          </header>
          <slot :item="item" />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* Same size and place as the big windows. Above them and the transfer card, below confirmations and toasts. */
.vf { position: fixed; inset: 0; z-index: 72; display: flex; align-items: center; justify-content: center; padding: 16px 20px var(--dock-space); background: var(--c-backdrop); }
.vf.maximized { padding: 0; }
.vf-win { position: relative; display: flex; flex-direction: column; width: var(--win-w); height: var(--win-h); border: 1px solid var(--c-border-strong); border-radius: 22px; overflow: hidden; background: #06080d; color: var(--c-text); transition: width 0.15s ease, height 0.15s ease, border-radius 0.15s ease; }
.vf.maximized .vf-win { width: 100vw; height: 100vh; }
.vf.maximized .vf-win, .vf-win:fullscreen { border: none; border-radius: 0; }
.vf-win:fullscreen { transition: none; }
.vf-head { flex: none; display: flex; align-items: center; gap: 12px; height: 52px; padding: 0 14px 0 20px; transition: opacity 0.2s ease; }
.vf-name { min-width: 0; font-size: var(--fs-md); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.vf-dim { flex: none; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.vf-space { flex: 1; align-self: stretch; }
.vf-sep { flex: none; width: 1px; height: 18px; background: var(--c-border-strong); }
.vf-head .icon-btn { flex: none; }
.vf-win.overlay .vf-head { position: absolute; inset: 0 0 auto; z-index: 1; height: 84px; padding-bottom: 32px; background: linear-gradient(rgba(0, 0, 0, 0.85), rgba(0, 0, 0, 0.65) 55%, transparent); }
.vf-win.idle { cursor: none; }
.vf-win.idle .vf-head { opacity: 0; pointer-events: none; }
.vf-enter-active, .vf-leave-active { transition: opacity 0.14s ease; }
.vf-enter-from, .vf-leave-to { opacity: 0; }

.phone .vf { padding: 0; }
.phone .vf-win { width: 100%; height: 100%; border: none; border-radius: 0; }
.phone .vf-head { gap: 6px; padding: 0 6px 0 16px; }
.phone .vf-sep { display: none; }
</style>
