<script setup>
// Shows a PDF for reading. A new tab has the browser's own reader, to search or print.
import { computed, ref, watch } from 'vue'
import Icon from '../Icon.vue'
import ViewerFrame from './ViewerFrame.vue'
import CannotShow from './CannotShow.vue'
import PdfPages from './PdfPages.vue'
import { mediaUrl } from '../../lib/files'
import { viewer } from './viewer'

const item = computed(() => (viewer.kind === 'pdf' ? viewer.list[viewer.index] : null))
const pages = ref(null)
const at = ref(null) // { page, count }
const error = ref('')
watch(item, () => {
  at.value = null
  error.value = ''
})

const openTab = () => window.open(mediaUrl(item.value), '_blank', 'noopener')
const keys = (e) => ({
  '+': () => pages.value?.zoomIn(),
  '=': () => pages.value?.zoomIn(),
  '-': () => pages.value?.zoomOut(),
  0: () => pages.value?.reset(),
}[e.key])
</script>

<template>
  <ViewerFrame kind="pdf" :count="at ? `${at.page} / ${at.count}` : ''" :keys="keys">
    <template #actions>
      <button class="icon-btn" tabindex="-1" @click="openTab"><Icon name="tab" :size="16" /></button>
    </template>
    <div v-if="error && item" class="pdf-error">
      <CannotShow :item="item" icon="file" :text="error">
        <button class="btn" @click="openTab"><Icon name="tab" :size="13" /><span>Open in New Tab</span></button>
      </CannotShow>
    </div>
    <PdfPages v-else-if="item" :key="item.path" ref="pages" :item="item" @page="at = $event" @failed="error = $event" />
  </ViewerFrame>
</template>

<style scoped>
.pdf-error { flex: 1; display: grid; place-items: center; }
</style>
