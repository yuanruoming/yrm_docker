<script setup>
// One phone page: the header (back arrow, or a title that opens a list of pages) and a body.
import { ref } from 'vue'
import Icon from '../Icon.vue'
import { openMenuForAnchor } from '../../lib/menu'

defineProps({
  title: { type: String, required: true },
  back: Boolean,
  menu: { type: Array, default: null }, // menu items (lib/menu.js) behind the title
  fill: Boolean, // the content scrolls by itself (editor, logs, terminal)
})
const emit = defineEmits(['back'])
const titleRef = ref(null)
</script>

<template>
  <section class="ps">
    <header class="ps-head" :class="{ sub: back }">
      <button v-if="back" class="ps-btn" aria-label="Back" @click="emit('back')"><Icon name="back" :size="24" /></button>
      <button v-if="menu" ref="titleRef" class="ps-title" @click="openMenuForAnchor(titleRef, menu)">
        <span>{{ title }}</span><Icon name="chevron" :size="18" />
      </button>
      <h1 v-else class="ps-title"><span>{{ title }}</span></h1>
      <slot name="actions" />
    </header>
    <slot name="top" />
    <div class="ps-body" :class="{ fill }"><slot /></div>
  </section>
</template>

<style scoped>
.ps { position: fixed; inset: 0 0 var(--bar-h); display: flex; flex-direction: column; background: var(--ph-bg); color: var(--c-text); }
.ps-head { flex: none; display: flex; align-items: center; gap: 2px; min-height: 60px; padding: 8px 8px 4px 18px; }
.ps-head.sub { padding-left: 4px; }
.ps-title { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; border: none; background: none; color: inherit; font-size: 22px; font-weight: 600; text-align: left; }
.sub .ps-title { font-size: 18px; }
button.ps-title { height: 44px; }
.ps-title span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ps-title .ico { color: var(--c-text-3); }
.ps-head :deep(.ps-btn) { width: 44px; height: 44px; flex: none; display: grid; place-items: center; border: none; border-radius: 50%; background: none; color: var(--c-text-2); }
.ps-head :deep(.ps-btn:active) { background: var(--ph-card-2); }
.ps-head :deep(.ps-btn:disabled) { opacity: 0.4; }
.ps-head :deep(.am-btn) { width: 44px; height: 44px; border: none; border-radius: 50%; background: none; }
.ps-body { flex: 1; min-height: 0; overflow-y: auto; padding: 8px 14px 20px; overscroll-behavior: contain; }
.ps-body.fill { display: flex; flex-direction: column; overflow: hidden; padding-bottom: 10px; }
</style>
