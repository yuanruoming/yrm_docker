<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { confirmState, resolveConfirm } from '../lib/confirm'

const okRef = ref(null)

function onKey(e) {
  if (!confirmState.open) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    resolveConfirm(false)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    e.stopPropagation()
    resolveConfirm(true)
  }
}

watch(() => confirmState.open, async (open) => {
  if (open) {
    // Capture phase so Esc/Enter don't also reach modals underneath.
    window.addEventListener('keydown', onKey, true)
    await nextTick()
    okRef.value?.focus()
  } else {
    window.removeEventListener('keydown', onKey, true)
  }
})

onUnmounted(() => window.removeEventListener('keydown', onKey, true))
</script>

<template>
  <Transition name="cf">
    <div v-if="confirmState.open" class="cf-backdrop" @click.self="resolveConfirm(false)">
      <div class="cf-card" role="alertdialog" aria-modal="true" :aria-label="confirmState.title">
        <div class="cf-icon" :class="{ danger: confirmState.danger }">
          <svg v-if="confirmState.danger" viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>
          <svg v-else viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>
        </div>
        <h3 class="cf-title">{{ confirmState.title }}</h3>
        <p v-if="confirmState.message" class="cf-msg">{{ confirmState.message }}</p>
        <div class="cf-actions">
          <button type="button" class="cf-btn" @click="resolveConfirm(false)">{{ confirmState.cancelText }}</button>
          <button
            ref="okRef"
            type="button"
            class="cf-btn"
            :class="confirmState.danger ? 'danger' : 'primary'"
            @click="resolveConfirm(true)"
          >{{ confirmState.confirmText }}</button>
        </div>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.cf-backdrop {
  position: fixed;
  inset: 0;
  z-index: 100;
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
}
.cf-card {
  width: min(360px, 92vw);
  padding: 22px 22px 18px;
  border-radius: 20px;
  background: rgba(22, 27, 40, 0.96);
  border: 1px solid rgba(255, 255, 255, 0.16);
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.45);
  color: #f3f6fc;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}
.cf-icon {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(59, 130, 246, 0.18);
  color: #93c5fd;
}
.cf-icon.danger { background: rgba(239, 68, 68, 0.18); color: #fca5a5; }
.cf-title { font-size: 16px; font-weight: 600; }
.cf-msg {
  font-size: 13px;
  line-height: 1.5;
  color: rgba(255, 255, 255, 0.7);
  word-break: break-word;
}
.cf-actions {
  width: 100%;
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  margin-top: 8px;
}
.cf-btn {
  padding: 9px 12px;
  border-radius: 11px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.08);
  color: #fff;
  font-size: 13px;
  cursor: pointer;
}
.cf-btn:hover { background: rgba(255, 255, 255, 0.14); }
.cf-btn.primary { background: #3b82f6; border-color: #60a5fa; }
.cf-btn.primary:hover { background: #2563eb; }
.cf-btn.danger { background: rgba(239, 68, 68, 0.85); border-color: rgba(248, 113, 113, 0.9); }
.cf-btn.danger:hover { background: #dc2626; }
.cf-btn:focus-visible { outline: 2px solid rgba(255, 255, 255, 0.6); outline-offset: 2px; }

.cf-enter-active, .cf-leave-active { transition: opacity 0.15s ease; }
.cf-enter-active .cf-card, .cf-leave-active .cf-card { transition: transform 0.15s ease; }
.cf-enter-from, .cf-leave-to { opacity: 0; }
.cf-enter-from .cf-card, .cf-leave-to .cf-card { transform: scale(0.96); }
</style>
