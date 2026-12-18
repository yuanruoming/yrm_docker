<script setup>
// The bottom bar of the phone layout, in place of the Dock.
import Icon from '../Icon.vue'

defineProps({ active: { type: String, required: true } })
const emit = defineEmits(['go'])
const TABS = [
  { key: 'home', label: 'Home', icon: 'home' },
  { key: 'docker', label: 'Docker', icon: 'containers' },
  { key: 'files', label: 'Files', icon: 'folder' },
  { key: 'settings', label: 'Settings', icon: 'settings' },
]
</script>

<template>
  <nav class="pb">
    <button v-for="t in TABS" :key="t.key" :class="{ on: active === t.key }" @click="emit('go', t.key)">
      <Icon :name="t.icon" :size="21" />
      <span>{{ t.label }}</span>
    </button>
  </nav>
</template>

<style scoped>
/* Above the windows, below every dialog. */
.pb {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 65;
  height: var(--bar-h);
  display: flex;
  background: #0a0e16;
  border-top: 1px solid var(--c-border);
}
.pb button {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  border: none;
  background: none;
  color: var(--c-text-3);
  font-size: 11px;
}
.pb button.on { color: var(--c-accent-text); }
.typing .pb { display: none; }
</style>
