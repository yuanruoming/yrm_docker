<script setup>
// Time of day as 'HH:MM', chosen from a panel that floats above the page: an hour, then
// minutes in steps of five.
import { nextTick, ref } from 'vue'
import { useEscape } from '../lib/escape'
import { isPhone } from '../lib/phone'
import Icon from './Icon.vue'

const time = defineModel({ type: String, required: true })

const pad = (n) => String(n).padStart(2, '0')
const PARTS = [
  { name: 'Hour', values: Array.from({ length: 24 }, (_, i) => pad(i)) },
  { name: 'Minute', values: Array.from({ length: 12 }, (_, i) => pad(i * 5)) },
]

const open = ref(false)
const button = ref(null)
const panel = ref(null)
const pos = ref({})
useEscape(() => open.value, () => { open.value = false })

async function show() {
  open.value = true
  await nextTick()
  const at = button.value.getBoundingClientRect()
  const { offsetWidth: w, offsetHeight: h } = panel.value
  const top = at.bottom + 6 + h > window.innerHeight - 8 ? at.top - h - 6 : at.bottom + 6
  pos.value = { top: `${Math.max(8, top)}px`, left: `${Math.max(8, Math.min(at.left, window.innerWidth - w - 8))}px` }
}

function pick(part, value) {
  const now = time.value.split(':')
  now[part] = value
  time.value = now.join(':')
  if (part === 1) open.value = false
}
</script>

<template>
  <button ref="button" type="button" class="text-in tp-btn" :class="{ on: open }" :aria-expanded="open" @click="show">{{ time }}<Icon name="clock" :size="13" /></button>
  <Teleport to="body">
    <div v-if="open" class="tp-back" :class="{ large: isPhone }" @click.self="open = false">
      <div ref="panel" class="tp" role="dialog" aria-label="Time" :style="pos">
        <template v-for="(part, i) in PARTS" :key="part.name">
          <div class="tp-name">{{ part.name }}</div>
          <div class="tp-grid">
            <button v-for="v in part.values" :key="v" type="button" :class="{ on: time.split(':')[i] === v }" :aria-label="`${part.name} ${v}`" @click="pick(i, v)">{{ v }}</button>
          </div>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.text-in.tp-btn { display: inline-flex; align-items: center; gap: 8px; flex: none; width: auto; padding: 6px 9px; font-size: var(--fs-sm); cursor: pointer; font-variant-numeric: tabular-nums; }
.tp-btn .ico { color: var(--c-text-3); }
.tp-btn.on { border-color: var(--c-accent-border); }
.tp-back { position: fixed; inset: 0; z-index: 105; }
.tp { position: fixed; padding: 10px 12px 12px; border: 1px solid var(--c-border-strong); border-radius: var(--r-lg); background: var(--c-dialog); box-shadow: 0 14px 40px rgba(0, 0, 0, 0.45); backdrop-filter: blur(16px); }
.tp-name { margin: 2px 0 5px 4px; font-size: var(--fs-xs); color: var(--c-text-3); }
.tp-grid + .tp-name { margin-top: 10px; }
.tp-grid { display: grid; grid-template-columns: repeat(6, 36px); gap: 3px; }
.tp-grid button { height: 28px; border: none; border-radius: var(--r-sm); background: transparent; color: var(--c-text-2); font-size: var(--fs-sm); font-variant-numeric: tabular-nums; cursor: pointer; }
.tp-grid button:hover { background: var(--c-hover); color: var(--c-text); }
.tp-grid button.on { background: var(--c-accent); color: #fff; }
.phone .text-in.tp-btn { min-height: 42px; font-size: 16px; }
.large .tp-grid { grid-template-columns: repeat(6, 48px); gap: 4px; }
.large .tp-grid button { height: 42px; font-size: 15px; }
</style>
