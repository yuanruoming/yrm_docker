<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'

// Interactive shell inside a container, embedded in a detail page.
const props = defineProps({
  containerId: { type: String, default: '' },
  active: Boolean, // the session only exists while visible
})

const shell = ref('/bin/sh')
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
  ws = new WebSocket(`${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(props.containerId)}/exec?shell=${encodeURIComponent(shell.value)}`)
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
  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) ws.send(data)
  })

  resizeObserver = new ResizeObserver(() => sendResize())
  resizeObserver.observe(hostRef.value)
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
      <select v-model="shell" class="text-in tv-shell" @change="start">
        <option value="/bin/sh">/bin/sh</option>
        <option value="/bin/bash">/bin/bash</option>
        <option value="/bin/ash">/bin/ash</option>
      </select>
      <button class="btn small" @click="start">Reconnect</button>
    </div>
    <div ref="hostRef" class="tv-host"></div>
  </div>
</template>

<style scoped>
.tv { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; }
.tv-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.tv-spacer { flex: 1; }
.tv-status { font-size: 12px; color: var(--c-text-3); }
.tv-status.on { color: var(--c-success-text); }
.tv-shell { width: auto; padding: 5px 8px; font-size: 12px; background: #161d2d; }
.tv-host {
  flex: 1;
  min-height: 0;
  padding: 8px;
  border-radius: var(--r-md);
  border: 1px solid var(--c-border);
  background: #0b0f17;
  overflow: hidden;
}
</style>
