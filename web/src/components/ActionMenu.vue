<script setup>
import { nextTick, onUnmounted, ref } from 'vue'
import Icon from './Icon.vue'

// items: [{ label, icon, danger?, disabled?, hint?, action: () => void }]
const props = defineProps({
  items: { type: Array, default: () => [] },
  title: { type: String, default: 'More actions' },
})

const open = ref(false)
const btnRef = ref(null)
const menuRef = ref(null)
const pos = ref({ top: 0, left: 0 })

function place() {
  const r = btnRef.value?.getBoundingClientRect()
  if (!r) return
  const menuH = menuRef.value?.offsetHeight || props.items.length * 34 + 10
  const menuW = menuRef.value?.offsetWidth || 190
  let top = r.bottom + 6
  if (top + menuH > window.innerHeight - 8) top = Math.max(8, r.top - menuH - 6)
  let left = r.right - menuW
  if (left < 8) left = 8
  pos.value = { top, left }
}

function onOutside(e) {
  if (btnRef.value?.contains(e.target) || menuRef.value?.contains(e.target)) return
  close()
}
function onKey(e) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    close()
  }
}

async function toggle() {
  if (open.value) return close()
  open.value = true
  place()
  await nextTick()
  place()
  document.addEventListener('pointerdown', onOutside, true)
  document.addEventListener('keydown', onKey, true)
  window.addEventListener('resize', close)
  document.addEventListener('scroll', close, true)
}

function close() {
  open.value = false
  document.removeEventListener('pointerdown', onOutside, true)
  document.removeEventListener('keydown', onKey, true)
  window.removeEventListener('resize', close)
  document.removeEventListener('scroll', close, true)
}

function run(item) {
  if (item.disabled) return
  close()
  item.action?.()
}

onUnmounted(close)
</script>

<template>
  <button ref="btnRef" type="button" class="am-btn" :class="{ on: open }" :title="title" @click.stop="toggle">
    <Icon name="more" :size="16" />
  </button>
  <Teleport to="body">
    <div
      v-if="open"
      ref="menuRef"
      class="am-menu"
      :style="{ top: pos.top + 'px', left: pos.left + 'px' }"
      role="menu"
    >
      <button
        v-for="item in items"
        :key="item.label"
        type="button"
        role="menuitem"
        class="am-item"
        :class="{ danger: item.danger, disabled: item.disabled }"
        :title="item.disabled ? item.hint || '' : ''"
        :aria-disabled="item.disabled ? 'true' : 'false'"
        @click="run(item)"
      >
        <Icon :name="item.icon" :size="14" />
        <span>{{ item.label }}</span>
      </button>
    </div>
  </Teleport>
</template>

<style scoped>
.am-btn {
  width: 30px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.07);
  color: rgba(255, 255, 255, 0.85);
  cursor: pointer;
  flex: none;
}
.am-btn:hover, .am-btn.on { background: rgba(255, 255, 255, 0.15); color: #fff; }
.am-menu {
  position: fixed;
  z-index: 95;
  min-width: 180px;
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
.am-item {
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
}
.am-item:hover { background: rgba(255, 255, 255, 0.1); }
.am-item.danger { color: #fca5a5; }
.am-item.danger:hover { background: rgba(239, 68, 68, 0.18); }
.am-item.disabled { opacity: 0.38; cursor: not-allowed; }
.am-item.disabled:hover { background: transparent; }
</style>
