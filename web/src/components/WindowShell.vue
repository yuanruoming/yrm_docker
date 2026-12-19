<script setup>
import { ref } from 'vue'
import Icon from './Icon.vue'
import SystemTile from './SystemTile.vue'
import { useEscape } from '../lib/escape'

// Shared frame for the big app windows (Files, Docker, Settings):
// left sidebar with logo + nav, top bar with page title + actions, scrolling body.
// `bare`: no sidebar, no padding and a low top bar, the content gets the room (built-in app window).
const props = defineProps({
  open: Boolean,
  bare: Boolean,
  minimizable: Boolean, // only where closing is more than hiding
  logo: { type: String, default: '' }, // SystemTile name
  title: { type: String, default: '' }, // window name next to the logo
  nav: { type: Array, default: () => [] }, // [{ key, label, icon }] or { heading }
  navBottom: { type: Array, default: () => [] },
  active: { type: String, default: '' },
  heading: { type: String, default: '' }, // page title in the top bar
  escape: { type: Function, default: null }, // optional Esc handler (e.g. go back from a detail view)
})
const emit = defineEmits(['select', 'close', 'minimize', 'menu']) // menu: right click on a nav entry (event, key)
useEscape(() => props.open, () => (props.escape ? props.escape() : emit('close')), { page: true })

const maximized = ref(false)
</script>

<template>
  <!-- v-show, not v-if: hiding keeps page, scroll and search state for the next open. -->
  <div v-show="open" class="ws-backdrop" :class="{ maximized }">
    <div class="ws-window" :class="{ maximized }">
      <aside v-if="!bare" class="ws-sidebar">
        <div class="ws-brand">
          <SystemTile :name="logo" :size="30" />
          <span>{{ title }}</span>
        </div>

        <nav class="ws-nav">
          <template v-for="n in nav" :key="n.key || n.heading">
            <div v-if="n.heading" class="ws-nav-head">{{ n.heading }}</div>
            <button v-else :class="{ active: active === n.key }" @click="emit('select', n.key)" @contextmenu="emit('menu', $event, n.key)">
              <Icon :name="n.icon" :size="15" />
              <span>{{ n.label }}</span>
            </button>
          </template>
        </nav>

        <nav v-if="navBottom.length" class="ws-nav ws-nav-bottom">
          <button v-for="n in navBottom" :key="n.key" :class="{ active: active === n.key }" @click="emit('select', n.key)">
            <Icon :name="n.icon" :size="15" />
            <span>{{ n.label }}</span>
          </button>
        </nav>
      </aside>

      <div class="ws-main">
        <header class="ws-head" :class="{ bare }">
          <h2 class="ws-heading"><slot name="heading">{{ heading }}</slot></h2>
          <div class="ws-actions">
            <slot name="actions" />
            <span v-if="$slots.actions" class="ws-sep"></span>
            <button v-if="minimizable" class="icon-btn ws-frame" @click="emit('minimize')">
              <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true">
                <line x1="5" y1="12" x2="19" y2="12" />
              </svg>
            </button>
            <button class="icon-btn ws-frame" @click="maximized = !maximized">
              <svg v-if="!maximized" viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="15 3 21 3 21 9" /><polyline points="9 21 3 21 3 15" />
                <line x1="21" y1="3" x2="14" y2="10" /><line x1="3" y1="21" x2="10" y2="14" />
              </svg>
              <svg v-else viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <polyline points="4 14 10 14 10 20" /><polyline points="20 10 14 10 14 4" />
                <line x1="14" y1="10" x2="21" y2="3" /><line x1="3" y1="21" x2="10" y2="14" />
              </svg>
            </button>
            <button class="icon-btn ws-frame" @click="emit('close')">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true">
                <line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" />
              </svg>
            </button>
          </div>
        </header>

        <div class="ws-body" :class="{ bare }">
          <slot />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ws-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  background: var(--c-backdrop);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  /* Bottom space keeps the Dock (z-index 65) visible for switching windows. */
  padding: 16px 20px var(--dock-space);
}
/* Maximized covers the Dock too. */
.ws-backdrop.maximized { padding: 0; z-index: 66; }
.ws-window {
  width: var(--win-w);
  height: var(--win-h);
  background: var(--c-window);
  border: 1px solid var(--c-border-strong);
  border-radius: 22px;
  display: flex;
  overflow: hidden;
  color: var(--c-text);
  transition: width 0.15s ease, height 0.15s ease, border-radius 0.15s ease;
}
.ws-window.maximized { width: 100vw; height: 100vh; border-radius: 0; border: none; }

.ws-sidebar {
  width: 196px;
  flex-shrink: 0;
  background: var(--c-sidebar);
  border-right: 1px solid var(--c-border);
  padding: 16px 12px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.ws-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 6px;
  font-size: var(--fs-lg);
  font-weight: 600;
}
.ws-nav { display: flex; flex-direction: column; gap: 4px; min-height: 0; overflow-y: auto; }
.ws-nav button { flex: none; min-width: 0; }
.ws-nav button .ico { flex: none; }
.ws-nav button span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ws-nav-head { flex: none; padding: 14px 12px 4px; font-size: 12px; color: var(--c-text-3); }
.ws-nav-bottom { flex: none; margin-top: auto; padding-top: 12px; border-top: 1px solid var(--c-border); }
.ws-nav button {
  display: flex;
  align-items: center;
  gap: 10px;
  text-align: left;
  padding: 9px 12px;
  border-radius: var(--r-md);
  border: 1px solid transparent;
  background: transparent;
  color: var(--c-text-2);
  cursor: pointer;
  font-size: var(--fs-md);
}
.ws-nav button:hover { background: var(--c-hover); }
.ws-nav button.active {
  background: var(--c-accent-soft);
  border-color: rgba(96, 165, 250, 0.35);
  color: var(--c-accent-text);
  font-weight: 500;
}

.ws-main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.ws-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 56px;
  padding: 10px 14px 10px 20px;
  border-bottom: 1px solid var(--c-border);
  flex-shrink: 0;
}
.ws-head.bare { min-height: 40px; padding: 4px 12px 4px 10px; }
.ws-head.bare .ws-actions { gap: 4px; }
.ws-heading { font-size: var(--fs-lg); font-weight: 600; display: flex; align-items: center; gap: 6px; flex: 1; min-width: 0; }
.ws-actions { display: flex; align-items: center; gap: 8px; }
.ws-sep { width: 1px; height: 18px; background: var(--c-border-strong); margin: 0 2px; }
.ws-body { flex: 1; min-height: 0; padding: 18px 20px; display: flex; flex-direction: column; }
.ws-body.bare { padding: 0; }
</style>
