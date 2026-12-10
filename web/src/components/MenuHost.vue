<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { closeMenu, menuState } from '../lib/menu'
import Icon from './Icon.vue'

const menuRef = ref(null)
const pos = ref({ top: 0, left: 0 })

function place() {
  const el = menuRef.value
  const w = el?.offsetWidth || 190
  const h = el?.offsetHeight || 200
  const vw = window.innerWidth
  const vh = window.innerHeight
  let top
  let left
  if (menuState.anchor) {
    const r = menuState.anchor.getBoundingClientRect()
    top = r.bottom + 6
    if (top + h > vh - 8) top = r.top - h - 6
    left = r.right - w
  } else {
    top = menuState.y
    left = menuState.x
    if (top + h > vh - 8) top = menuState.y - h
    if (left + w > vw - 8) left = menuState.x - w
  }
  pos.value = { top: Math.max(8, top), left: Math.max(8, Math.min(left, vw - w - 8)) }
}

function onOutside(e) {
  if (menuRef.value?.contains(e.target)) return
  if (menuState.anchor?.contains(e.target)) return // the ••• button toggles itself
  closeMenu()
}
function onKey(e) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    closeMenu()
  }
}

function listen(on) {
  const fn = on ? 'addEventListener' : 'removeEventListener'
  document[fn]('pointerdown', onOutside, true)
  document[fn]('keydown', onKey, true)
  document[fn]('scroll', closeMenu, true)
  window[fn]('resize', closeMenu)
  window[fn]('blur', closeMenu)
}

watch(() => [menuState.open, menuState.x, menuState.y, menuState.anchor, menuState.items], async () => {
  listen(false)
  if (!menuState.open) return
  place()
  await nextTick()
  place()
  listen(true)
})

function run(item) {
  if (item.disabled) return
  closeMenu()
  item.action?.()
}

onUnmounted(() => listen(false))
</script>

<template>
  <div
    v-if="menuState.open"
    ref="menuRef"
    class="mh-menu"
    :style="{ top: pos.top + 'px', left: pos.left + 'px' }"
    role="menu"
    @contextmenu.prevent
  >
    <template v-for="(item, i) in menuState.items" :key="i">
      <div v-if="item.sep" class="mh-sep"></div>
      <button
        v-else
        type="button"
        role="menuitem"
        class="mh-item"
        :class="{ danger: item.danger, disabled: item.disabled }"
        :title="item.disabled ? item.hint || '' : item.note || ''"
        :aria-disabled="item.disabled ? 'true' : 'false'"
        @click="run(item)"
      >
        <Icon v-if="item.icon" :name="item.icon" :size="14" />
        <span v-else class="mh-noic"></span>
        <span>{{ item.label }}</span>
        <i v-if="item.dot" class="mh-dot"></i>
      </button>
    </template>
  </div>
</template>

<style scoped>
.mh-menu {
  position: fixed;
  z-index: 105;
  min-width: 190px;
  max-height: min(420px, 70vh);
  overflow-y: auto;
  padding: 5px;
  border-radius: 12px;
  background: rgba(22, 28, 42, 0.98);
  border: 1px solid rgba(255, 255, 255, 0.16);
  box-shadow: 0 14px 40px rgba(0, 0, 0, 0.45);
  backdrop-filter: blur(16px);
  display: flex;
  flex-direction: column;
  gap: 1px;
  color: #f3f6fc;
}
.mh-sep { height: 1px; margin: 4px 6px; background: rgba(255, 255, 255, 0.1); }
.mh-item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 7px 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: rgba(255, 255, 255, 0.88);
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
  white-space: nowrap;
}
.mh-noic { width: 14px; flex: none; }
.mh-dot { width: 7px; height: 7px; margin-left: auto; border-radius: 50%; background: var(--c-warn, #f59e0b); flex: none; }
.mh-item:hover { background: rgba(255, 255, 255, 0.1); }
.mh-item.danger { color: #fca5a5; }
.mh-item.danger:hover { background: rgba(239, 68, 68, 0.18); }
.mh-item.disabled { opacity: 0.38; cursor: not-allowed; }
.mh-item.disabled:hover { background: transparent; }
</style>
