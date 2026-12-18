<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { copyText } from '../../lib/clipboard'
import { isPhone } from '../../lib/phone'
import { KEYS, keyData, withCtrl } from '../../lib/termKeys'

// Interactive shell inside a container, embedded in a detail page.
const props = defineProps({
  containerId: { type: String, default: '' },
  active: Boolean, // the session only exists while visible
})

const hostRef = ref(null)
const connected = ref(false)

let term = null
let fitAddon = null
let ws = null
let resizeObserver = null

function sendResize() {
  if (!fitAddon || !term) return
  fitAddon.fit()
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify({ type: 'resize', rows: term.rows, cols: term.cols }))
  }
}

async function start() {
  stop()
  if (!props.active || !props.containerId) return
  await nextTick()
  if (!hostRef.value) return

  term = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    theme: { background: '#0b0f17', foreground: '#e2e8f0' },
  })
  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(hostRef.value)
  fitAddon.fit()

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  ws = new WebSocket(`${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(props.containerId)}/exec?shell=auto`)
  ws.binaryType = 'arraybuffer'
  ws.onopen = () => {
    connected.value = true
    sendResize()
    term?.focus()
  }
  ws.onmessage = (ev) => {
    term?.write(ev.data instanceof ArrayBuffer ? new Uint8Array(ev.data) : ev.data)
  }
  ws.onclose = () => {
    connected.value = false
    term?.write('\r\n\x1b[90m[session closed]\x1b[0m\r\n')
  }
  // Ctrl+C copies when text is selected (otherwise it interrupts as usual);
  // Ctrl+V pastes. Ctrl+Shift+C / Ctrl+Shift+V work too.
  term.attachCustomKeyEventHandler((e) => {
    if (e.type !== 'keydown' || !(e.ctrlKey || e.metaKey) || e.altKey) return true
    const k = e.key.toLowerCase()
    if (k === 'c' && (e.shiftKey || term.hasSelection())) {
      if (term.hasSelection()) copyText(term.getSelection())
      term.clearSelection()
      e.preventDefault()
      return false
    }
    if (k === 'v') return false // let the browser fire a paste event; xterm sends it to the shell
    return true
  })

  term.onData((data) => {
    send(ctrl.value ? withCtrl(data) : data)
    ctrl.value = false
  })

  resizeObserver = new ResizeObserver(() => sendResize())
  resizeObserver.observe(hostRef.value)
}

// Keys a phone's keyboard does not have. Ctrl applies to the next key.
const ctrl = ref(false)
function send(data) {
  if (ws && ws.readyState === WebSocket.OPEN) ws.send(data)
}
function press(key) {
  if (key === 'Ctrl') ctrl.value = !ctrl.value
  else {
    if (term) send(keyData(key, term.modes.applicationCursorKeysMode, ctrl.value))
    ctrl.value = false
  }
}

function stop() {
  resizeObserver?.disconnect()
  resizeObserver = null
  if (ws) {
    ws.onclose = null
    ws.close()
    ws = null
  }
  term?.dispose()
  term = null
  fitAddon = null
  connected.value = false
  ctrl.value = false
}

watch(() => [props.active, props.containerId], () => start(), { immediate: true })
onUnmounted(stop)
</script>

<template>
  <div class="tv">
    <div class="tv-bar">
      <slot name="left" />
      <span class="tv-spacer"></span>
      <span class="tv-status" :class="{ on: connected }">{{ connected ? 'Connected' : 'Disconnected' }}</span>
      <button class="btn small" @click="start">Reconnect</button>
    </div>
    <div ref="hostRef" class="tv-host"></div>
    <!-- mousedown.prevent: the terminal keeps the focus, so the keyboard stays open. -->
    <div v-if="isPhone" class="tv-keys" @mousedown.prevent>
      <button v-for="k in KEYS" :key="k.name" tabindex="-1" :class="{ on: k.name === 'Ctrl' && ctrl }" :disabled="!connected" :aria-label="k.name" @click="press(k.name)">{{ k.label }}</button>
    </div>
  </div>
</template>

<style scoped>
.tv { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
.tv-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; flex-shrink: 0; }
.tv-spacer { flex: 1; }
.phone .tv-spacer { display: none; }
.phone .tv-status { flex: 1; }
.tv-status { font-size: 12px; color: var(--c-text-3); }
.tv-status.on { color: var(--c-success-text); }
.tv-host {
  flex: 1;
  min-height: 0;
  padding: 8px;
  border-radius: var(--r-md);
  border: 1px solid var(--c-border);
  background: #0b0f17;
  overflow: hidden;
}
.tv-keys { flex: none; display: flex; gap: 6px; }
.tv-keys button { flex: 1; min-width: 0; height: 42px; border: none; border-radius: 10px; background: var(--ph-card-2); color: var(--c-text); font-size: 14px; }
.tv-keys button:active { background: #31405a; }
.tv-keys button.on { background: var(--c-accent); }
.tv-keys button:disabled { opacity: 0.4; }
</style>
