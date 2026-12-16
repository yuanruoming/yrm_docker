<script setup>
import { toastState, dismiss, pauseToast, resumeToast, splitName } from '../lib/toast'
import Icon from './Icon.vue'

function clickBody(t) {
  if (t.onClick) t.onClick()
}

// A leaving toast keeps its place while the others move up.
function holdPlace(el) {
  el.style.top = `${el.offsetTop}px`
}

function runAction(t) {
  dismiss(t.id)
  t.action?.fn?.()
}
</script>

<template>
  <div class="toast-stack" aria-live="polite">
    <TransitionGroup name="tst" @before-leave="holdPlace">
      <div
        v-for="t in toastState.items"
        :key="t.id"
        class="tst"
        :class="[t.kind, { clickable: !!t.onClick }]"
        role="status"
        @click="clickBody(t)"
        @mouseenter="pauseToast(t.id)"
        @mouseleave="resumeToast(t.id)"
      >
        <span class="tst-ic">
          <span v-if="t.kind === 'progress'" class="tst-spin"></span>
          <Icon v-else :name="t.kind === 'success' ? 'check' : t.kind === 'error' ? 'alert' : 'alert'" :size="15" :stroke="2.4" />
        </span>
        <span v-if="t.name" class="tst-msg parts"><span v-for="(part, i) in splitName(t.message, t.name)" :key="i">{{ part }}</span></span>
        <span v-else class="tst-msg">{{ t.message }}</span>
        <button v-if="t.action" class="tst-act" @click.stop="runAction(t)">{{ t.action.label }}</button>
        <button v-if="t.kind !== 'progress'" class="tst-x" @click.stop="dismiss(t.id)">
          <Icon name="x" :size="13" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-stack {
  position: fixed;
  /* Centered: the top right corner holds the buttons of the windows. */
  left: 50%;
  top: 18px;
  transform: translateX(-50%);
  z-index: 110;
  width: min(340px, calc(100vw - 36px));
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}
.tst {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 10px;
  /* Same width for every toast: one line, errors up to two. Hovering shows the rest of a longer text. */
  width: 100%;
  min-height: 44px;
  padding: 8px 10px 8px 12px;
  border-radius: 14px;
  background: rgba(22, 27, 40, 0.96);
  border: 1px solid rgba(255, 255, 255, 0.14);
  box-shadow: 0 12px 34px rgba(0, 0, 0, 0.4);
  backdrop-filter: blur(16px);
  color: #f3f6fc;
  font-size: 12.5px;
  line-height: 1.45;
}
.tst.clickable { cursor: pointer; }
.tst.clickable:hover { background: rgba(30, 36, 52, 0.98); }
.tst-ic {
  width: 24px;
  height: 24px;
  flex: none;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(59, 130, 246, 0.18);
  color: #93c5fd;
}
.tst.success .tst-ic { background: rgba(34, 197, 94, 0.2); color: #86efac; }
.tst.error .tst-ic { background: rgba(239, 68, 68, 0.2); color: #fca5a5; }
.tst.error { border-color: rgba(248, 113, 113, 0.35); }
.tst-msg {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 1;
  overflow: hidden;
}
.tst.error .tst-msg { -webkit-line-clamp: 2; }
/* Only the name gives way, so what happened to it always stays readable. */
.tst-msg.parts { display: flex; white-space: pre; }
.tst-msg.parts span { flex: none; }
.tst-msg.parts span:nth-child(2) { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.tst:hover .tst-msg { -webkit-line-clamp: none; }
.tst:hover .tst-msg.parts { display: block; white-space: pre-wrap; }
.tst-act {
  flex: none;
  padding: 4px 10px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.08);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.tst-act:hover { background: rgba(255, 255, 255, 0.16); }
.tst-x {
  flex: none;
  width: 22px;
  height: 22px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  border: none;
  background: none;
  color: rgba(255, 255, 255, 0.5);
  cursor: pointer;
}
.tst-x:hover { background: rgba(255, 255, 255, 0.1); color: #fff; }
.tst-spin {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  border: 2px solid rgba(147, 197, 253, 0.3);
  border-top-color: #93c5fd;
  animation: tst-rot 0.8s linear infinite;
}
@keyframes tst-rot { to { transform: rotate(360deg); } }

.tst-enter-active, .tst-leave-active, .tst-move { transition: opacity 0.18s ease, transform 0.18s ease; }
.tst-leave-active { position: absolute; }
.tst-enter-from, .tst-leave-to { opacity: 0; transform: translateY(-12px); }
</style>
