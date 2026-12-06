<script setup>
import { computed, ref, watch } from 'vue'

const props = defineProps({
  icon: { type: String, default: '' },
  name: { type: String, default: '' },
  size: { type: Number, default: 46 },
})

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
  <div
    class="app-icon-box"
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
.app-icon-box img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  background: rgba(255, 255, 255, 0.08);
}
.fallback-glyph {
  color: #fff;
  font-weight: 600;
  line-height: 1;
}
</style>
