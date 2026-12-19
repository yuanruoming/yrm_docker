<script setup>
import { ref } from 'vue'

// One app page in the built-in window, with a spinner until it has loaded.
defineProps({ url: { type: String, required: true }, shown: Boolean })
const loading = ref(true)
</script>

<template>
  <!-- Hidden with visibility: the page keeps its size and scroll position. -->
  <div class="af" :class="{ shown }">
    <span v-if="loading" class="af-spin"></span>
    <iframe :src="url" allow="fullscreen; clipboard-write; autoplay" @load="loading = false"></iframe>
  </div>
</template>

<style scoped>
.af { position: absolute; inset: 0; visibility: hidden; }
.af.shown { visibility: visible; }
.af iframe { position: absolute; inset: 0; width: 100%; height: 100%; border: 0; }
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
