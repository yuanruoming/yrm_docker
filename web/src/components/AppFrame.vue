<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'
import { apiFetch } from '../lib/api'

// One app page in the built-in window, with a spinner until it has loaded.
const props = defineProps({ app: { type: Object, required: true }, shown: Boolean })
const emit = defineEmits(['open-tab'])
const loading = ref(true)

// The page loads meanwhile: most apps can be shown, and the check may not reach the app.
const blocked = ref(false)
apiFetch(`/api/apps/${props.app.id}/embed?panel=${encodeURIComponent(window.location.origin)}`)
  .then((r) => { blocked.value = r.blocked })
  .catch(() => {})
</script>

<template>
  <!-- Hidden with visibility: the page keeps its size and scroll position. -->
  <div class="af" :class="{ shown }">
    <div v-if="blocked" class="af-blocked">
      <h3>{{ app.name }} can't be shown here</h3>
      <p>This app doesn't allow other pages to embed it.</p>
      <button class="btn primary" @click="emit('open-tab')"><Icon name="tab" :size="14" /><span>Open in New Tab</span></button>
    </div>
    <span v-else-if="loading" class="af-spin"></span>
    <iframe v-if="!blocked" :src="app.url" allow="fullscreen; clipboard-write; autoplay" @load="loading = false"></iframe>
  </div>
</template>

<style scoped>
.af { position: absolute; inset: 0; visibility: hidden; }
.af.shown { visibility: visible; }
.af iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
.af-blocked {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 20px;
  text-align: center;
}
.af-blocked h3 { max-width: 100%; margin: 0; font-size: var(--fs-lg); font-weight: 600; overflow-wrap: anywhere; }
.af-blocked p { margin: 0 0 10px; font-size: var(--fs-md); color: var(--c-text-2); }
.af-spin {
  position: absolute;
  inset: 0;
  margin: auto;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 3px solid rgba(255, 255, 255, 0.2);
  border-top-color: #fff;
  animation: af-spin 0.8s linear infinite;
}
@keyframes af-spin { to { transform: rotate(360deg); } }
</style>
