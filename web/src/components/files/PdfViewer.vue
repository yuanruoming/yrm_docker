<script setup>
// PDFs are shown by the browser's own reader, for reading only: its toolbar has
// tools whose changes would never reach the file. A new tab has the full reader.
import Icon from '../Icon.vue'
import ViewerFrame from './ViewerFrame.vue'
import { mediaUrl } from '../../lib/files'
import { viewer } from './viewer'

const openTab = () => window.open(mediaUrl(viewer.list[viewer.index]), '_blank', 'noopener')
</script>

<template>
  <ViewerFrame kind="pdf">
    <template #actions>
      <button class="icon-btn" tabindex="-1" @click="openTab"><Icon name="tab" :size="16" /></button>
    </template>
    <template #default="{ item }">
      <iframe class="pdf" :src="mediaUrl(item) + '#toolbar=0&navpanes=0'"></iframe>
    </template>
  </ViewerFrame>
</template>

<style scoped>
.pdf { flex: 1; min-height: 0; width: 100%; border: none; background: #2a2a2e; }
</style>
