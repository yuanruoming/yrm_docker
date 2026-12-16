<script setup>
// Full-window frame of the photo, video and PDF viewers: title bar, Esc, keyboard.
import { computed, onUnmounted, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import { useEscape } from '../../lib/escape'
import { viewer } from './viewer'
import { download, reveal, select } from './useFiles'

const props = defineProps({
  kind: { type: String, required: true },
  keys: { type: Function, default: () => null }, // (event) => action or null
  overlay: Boolean, // the title bar lies on the content
  idle: Boolean, // hides the title bar and the mouse
})
const root = ref(null)
defineExpose({ root })

const open = computed(() => viewer.kind === props.kind)
const item = computed(() => viewer.list[viewer.index])

function close() {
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
onUnmounted(() => window.removeEventListener('keydown', onKey, true))
</script>

<template>
  <Teleport to="body">
    <Transition name="vf">
      <div v-if="open" ref="root" class="vf" :class="{ overlay, idle }" role="dialog" aria-modal="true">
        <header class="vf-head">
          <span class="vf-name">{{ item?.name }}</span>
          <span v-if="viewer.list.length > 1" class="vf-dim">{{ viewer.index + 1 }} / {{ viewer.list.length }}</span>
          <span class="vf-space"></span>
          <slot name="actions" />
          <button class="icon-btn" tabindex="-1" @click="download([item])"><Icon name="pull" :size="16" /></button>
          <button class="icon-btn" tabindex="-1" @click="close"><Icon name="x" :size="18" /></button>
        </header>
        <slot :item="item" />
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* Above windows and the transfer card, below confirmations and toasts. */
.vf { position: fixed; inset: 0; z-index: 72; display: flex; flex-direction: column; background: #06080d; color: var(--c-text); }
.vf-head { flex: none; display: flex; align-items: center; gap: 12px; height: 52px; padding: 0 14px 0 20px; transition: opacity 0.2s ease; }
.vf-name { min-width: 0; font-size: var(--fs-md); font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.vf-dim { flex: none; font-size: var(--fs-sm); color: var(--c-text-3); font-variant-numeric: tabular-nums; }
.vf-space { flex: 1; }
.vf-head .icon-btn { flex: none; }
.vf.overlay .vf-head { position: absolute; inset: 0 0 auto; z-index: 1; height: 84px; padding-bottom: 32px; background: linear-gradient(rgba(0, 0, 0, 0.85), rgba(0, 0, 0, 0.65) 55%, transparent); }
.vf.idle { cursor: none; }
.vf.idle .vf-head { opacity: 0; pointer-events: none; }
.vf-enter-active, .vf-leave-active { transition: opacity 0.14s ease; }
.vf-enter-from, .vf-leave-to { opacity: 0; }
</style>
