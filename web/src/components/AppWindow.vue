<script setup>
// An app from the home page, shown inside the panel. The parent unmounts it on close,
// which frees the app's memory.
import { ref, watch } from 'vue'
import AppIcon from './AppIcon.vue'
import Icon from './Icon.vue'
import WindowShell from './WindowShell.vue'

const props = defineProps({
  open: Boolean,
  app: { type: Object, required: true },
})
const emit = defineEmits(['close'])

// The panel cannot call reload() on a page of another origin: a new frame does the same.
const round = ref(0)
const loading = ref(true)
function reload() {
  round.value++
  loading.value = true
}
watch(() => props.app.url, reload)

const openTab = () => window.open(props.app.url, '_blank', 'noopener,noreferrer')
</script>

<template>
  <WindowShell :open="open" bare @close="emit('close')">
    <template #heading>
      <AppIcon :icon="app.icon" :name="app.name" :size="24" />
      <span class="aw-name">{{ app.name }}</span>
    </template>
    <template #actions>
      <button class="btn small" @click="reload"><Icon name="restart" :size="13" /><span>Reload</span></button>
      <button class="btn small" @click="openTab"><Icon name="tab" :size="13" /><span>Open in New Tab</span></button>
    </template>
    <div class="aw-page">
      <span v-if="loading" class="aw-spin"></span>
      <iframe :key="round" :src="app.url" allow="fullscreen; clipboard-write; autoplay" @load="loading = false"></iframe>
    </div>
  </WindowShell>
</template>

<style scoped>
.aw-name { margin-left: 4px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.aw-page { position: relative; flex: 1; min-height: 0; }
.aw-page iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
.aw-spin {
  position: absolute;
  inset: 0;
  margin: auto;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  border: 3px solid rgba(255, 255, 255, 0.2);
  border-top-color: #fff;
  animation: aw-spin 0.8s linear infinite;
}
@keyframes aw-spin { to { transform: rotate(360deg); } }
</style>
