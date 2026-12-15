<script setup>
// The built-in app icons (Files, Docker, Settings): used on the Dock and as the window logo.
defineProps({
  name: { type: String, required: true }, // 'files' | 'docker' | 'settings'
  size: { type: Number, default: 46 },
})
</script>

<template>
  <div class="system-tile" :class="name" :style="{ width: size + 'px', height: size + 'px' }">
    <svg v-if="name === 'docker'" viewBox="0 0 24 24" :width="size * 0.54" :height="size * 0.54" fill="none" stroke="#fff" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <rect x="4" y="10" width="3.5" height="3.2" rx="0.5" />
      <rect x="8.5" y="10" width="3.5" height="3.2" rx="0.5" />
      <rect x="13" y="10" width="3.5" height="3.2" rx="0.5" />
      <rect x="8.5" y="6" width="3.5" height="3.2" rx="0.5" />
      <path d="M2.5 14.5h16.2c1.8 0 2.8-1.2 2.8-2.8 0 0-1.2-.6-2.2-.2-.3-1.2-1.2-2-1.2-2s-1 .8-1 2c0 .6.2 1 .2 1H2.5c0 3.6 2.8 6.5 7.8 6.5 4.9 0 8.5-2.3 10.2-5.8" />
    </svg>
    <svg v-else-if="name === 'files'" viewBox="0 0 24 24" :width="size * 0.54" :height="size * 0.54" fill="none" stroke="#fff" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M21.5 18.5a2 2 0 0 1-2 2h-15a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2h4.6l2 3h8.4a2 2 0 0 1 2 2z" />
      <path d="M2.5 10.5h19" />
    </svg>
    <svg v-else-if="name === 'settings'" viewBox="0 0 24 24" :width="size * 0.52" :height="size * 0.52" fill="none" stroke="#e2e8f0" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
    </svg>
  </div>
</template>

<style scoped>
.system-tile {
  flex: none;
  border-radius: 26%;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 6px 16px rgba(0, 0, 0, 0.35), inset 0 1px 0 rgba(255, 255, 255, 0.25);
}
.files { background: linear-gradient(145deg, #2dd4bf, #0f766e); }
.docker { background: linear-gradient(145deg, #0ea5e9, #0369a1); }
.settings { background: linear-gradient(145deg, #64748b, #334155); }
</style>
