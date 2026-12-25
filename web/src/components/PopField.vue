<script setup>
// A field that opens a panel floating above the page. The panel is the default slot, with
// close() to shut it. On a phone it gets the class `large`.
import { nextTick, ref } from 'vue'
import { useEscape } from '../lib/escape'
import { isPhone } from '../lib/phone'
import Icon from './Icon.vue'

defineProps({
  label: { type: String, required: true },
  text: { type: String, required: true },
  icon: { type: String, default: 'chevron' },
})

const open = ref(false)
const button = ref(null)
const panel = ref(null)
const pos = ref({})
const close = () => { open.value = false }
useEscape(() => open.value, close)

async function show() {
  open.value = true
  await nextTick()
  const at = button.value.getBoundingClientRect()
  const { offsetWidth: w, offsetHeight: h } = panel.value
  const top = at.bottom + 6 + h > window.innerHeight - 8 ? at.top - h - 6 : at.bottom + 6
  pos.value = { top: `${Math.max(8, top)}px`, left: `${Math.max(8, Math.min(at.left, window.innerWidth - w - 8))}px` }
}
</script>

<template>
  <span class="pf">
    <button ref="button" type="button" class="text-in pf-btn" :class="{ on: open }" :aria-label="`${label}: ${text}`" :aria-expanded="open" @click="show"><span>{{ text }}</span><Icon :name="icon" :size="13" /></button>
    <Teleport to="body">
      <div v-if="open" class="pf-back" @click.self="close">
        <div ref="panel" class="pf-panel" :class="{ large: isPhone }" role="dialog" :aria-label="label" :style="pos"><slot :close="close" /></div>
      </div>
    </Teleport>
  </span>
</template>

<style scoped>
.pf { display: inline-flex; flex: none; }
.text-in.pf-btn { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 6px 9px; font-size: var(--fs-sm); font-variant-numeric: tabular-nums; white-space: nowrap; cursor: pointer; }
.pf-btn .ico { color: var(--c-text-3); }
.pf-btn.on { border-color: var(--c-accent-border); }
.phone .text-in.pf-btn { min-height: 42px; font-size: 16px; }
.pf-back { position: fixed; inset: 0; z-index: 105; }
.pf-panel { position: fixed; padding: 10px 12px 12px; border: 1px solid var(--c-border-strong); border-radius: var(--r-lg); background: var(--c-dialog); box-shadow: 0 14px 40px rgba(0, 0, 0, 0.45); backdrop-filter: blur(16px); }
</style>
