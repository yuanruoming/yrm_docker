<script setup>
import { computed, ref, watch } from 'vue'

const props = defineProps({
  icon: { type: String, default: '' },
  name: { type: String, default: '' },
  size: { type: Number, default: 46 },
  // Linked container state: '' (not linked / running) | stopped | problem | missing
  status: { type: String, default: '' },
})

const dotTitle = computed(() => ({
  stopped: 'Container stopped',
  problem: 'Container has a problem',
  missing: 'Linked container not found',
}[props.status] || ''))

const imgError = ref(false)
watch(() => props.icon, () => { imgError.value = false })

const isImage = computed(() => {
  const v = (props.icon || '').trim()
  return !imgError.value && (v.startsWith('/') || v.startsWith('http://') || v.startsWith('https://'))
})

const fallbackChar = computed(() => {
  const v = (props.icon || '').trim()
  if (v && !v.startsWith('/') && !v.startsWith('http') && v !== '🌐') {
    return v
  }
  const n = (props.name || '').trim()
  return n ? n[0].toUpperCase() : '•'
})

const hue = computed(() => {
  const s = (props.name || 'app').toLowerCase()
  let hash = 0
  for (let i = 0; i < s.length; i++) {
    hash = (hash * 31 + s.charCodeAt(i)) % 360
  }
  return hash
})
</script>

<template>
  <div class="app-icon-wrap" :style="{ width: size + 'px', height: size + 'px' }">
    <div
      class="app-icon-box"
      :class="{ image: isImage, dimmed: status === 'stopped' || status === 'missing' }"
      :style="{
        width: size + 'px',
        height: size + 'px',
        '--hue': hue,
        fontSize: Math.round(size * 0.46) + 'px',
      }"
    >
      <img v-if="isImage" :src="icon" alt="" @error="imgError = true" />
      <span v-else class="fallback-glyph">{{ fallbackChar }}</span>
    </div>
    <i
      v-if="dotTitle"
      class="app-status-dot"
      :class="status"
      :style="{ width: Math.max(9, Math.round(size * 0.2)) + 'px', height: Math.max(9, Math.round(size * 0.2)) + 'px' }"
    ></i>
  </div>
</template>

<style scoped>
.app-icon-box {
  border-radius: 26%;
  background: linear-gradient(145deg, hsl(var(--hue), 62%, 52%), hsl(var(--hue), 62%, 34%));
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
  box-shadow: 0 6px 16px rgba(0, 0, 0, 0.35), inset 0 1px 0 rgba(255, 255, 255, 0.28);
  user-select: none;
}
/* Neutral behind a picture: a color would show as a frame around logos with a clear edge. */
.app-icon-box.image { background: linear-gradient(#2a3548, #161d2b); }
.app-icon-wrap { position: relative; flex-shrink: 0; }
.app-icon-box.dimmed { filter: grayscale(0.7) brightness(0.75); }
.app-status-dot {
  position: absolute;
  right: -2px;
  bottom: -2px;
  border-radius: 50%;
  background: #ef4444;
  border: 2px solid rgba(15, 20, 30, 0.9);
  box-shadow: 0 0 6px rgba(239, 68, 68, 0.6);
}
.app-status-dot.missing { background: #94a3b8; box-shadow: none; }
.app-status-dot.problem { background: #f59e0b; box-shadow: 0 0 6px rgba(245, 158, 11, 0.6); }
.app-icon-box img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.fallback-glyph {
  color: #fff;
  font-weight: 600;
  line-height: 1;
}
</style>
