<script setup>
// Shared small dialog: title bar with ×, body slot, footer slot.
// Never closes on backdrop click (project rule) — only × or the footer buttons.
// With `form`, the card is a <form> and Enter submits it (emits "submit").
import { useEscape } from '../lib/escape'

const props = defineProps({
  open: Boolean,
  title: { type: String, default: '' },
  width: { type: Number, default: 420 },
  form: Boolean,
})
const emit = defineEmits(['close', 'submit'])
useEscape(() => props.open, () => emit('close'))
</script>

<template>
  <Teleport to="body">
    <Transition name="bm">
      <div v-if="open" class="bm-backdrop">
        <component
          :is="form ? 'form' : 'div'"
          class="bm-card"
          role="dialog"
          aria-modal="true"
          :aria-label="title"
          :style="{ width: `min(${width}px, 94vw)` }"
          @submit.prevent="emit('submit')"
        >
          <header class="bm-head">
            <h3 class="bm-title">{{ title }}</h3>
            <button type="button" class="icon-btn" title="Close" @click="emit('close')">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></svg>
            </button>
          </header>
          <div class="bm-body">
            <slot />
          </div>
          <footer v-if="$slots.footer" class="bm-foot">
            <slot name="footer" />
          </footer>
        </component>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.bm-backdrop {
  position: fixed;
  inset: 0;
  z-index: 70;
  background: var(--c-backdrop);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}
.bm-card {
  max-height: 90vh;
  display: flex;
  flex-direction: column;
  background: var(--c-dialog);
  border: 1px solid var(--c-border-strong);
  border-radius: var(--r-xl);
  box-shadow: var(--shadow-dialog);
  color: var(--c-text);
  overflow: hidden;
}
.bm-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 16px 4px 20px;
}
.bm-title { font-size: var(--fs-lg); font-weight: 600; }
.bm-body {
  padding: 12px 20px 4px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  overflow-y: auto;
}
.bm-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 16px 20px 18px;
}

.bm-enter-active, .bm-leave-active { transition: opacity 0.15s ease; }
.bm-enter-active .bm-card, .bm-leave-active .bm-card { transition: transform 0.15s ease; }
.bm-enter-from, .bm-leave-to { opacity: 0; }
.bm-enter-from .bm-card, .bm-leave-to .bm-card { transform: scale(0.97); }
</style>
