<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { useEscape } from '../lib/escape'

const props = defineProps({
  open: Boolean,
  container: { type: Object, default: null },
})

const emit = defineEmits(['close'])
useEscape(() => props.open, () => emit('close'))

const shell = ref('/bin/sh')
const termHostRef = ref(null)

let term = null
let fitAddon = null
let ws = null
let resizeObserver = null

function sendResize() {
  if (!fitAddon || !term || !ws || ws.readyState !== WebSocket.OPEN) return
  fitAddon.fit()
  ws.send(JSON.stringify({ type: 'resize', rows: term.rows, cols: term.cols }))
}

async function initTerminal() {
  cleanup()
  if (!props.open || !props.container?.id) return
  await nextTick()
  if (!termHostRef.value) return

  term = new Terminal({
    cursorBlink: true,
    fontSize: 13,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    theme: {
      background: '#0b0f17',
      foreground: '#e2e8f0',
    },
  })
  fitAddon = new FitAddon()
  term.loadAddon(fitAddon)
  term.open(termHostRef.value)
  fitAddon.fit()

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const url = `${proto}//${window.location.host}/api/docker/containers/${encodeURIComponent(props.container.id)}/exec?shell=${encodeURIComponent(shell.value)}`
  ws = new WebSocket(url)
  ws.binaryType = 'arraybuffer'

  ws.onopen = () => {
    sendResize()
    term.focus()
  }
  ws.onmessage = (ev) => {
    if (ev.data instanceof ArrayBuffer) {
      term.write(new Uint8Array(ev.data))
    } else {
      term.write(ev.data)
    }
  }
  ws.onclose = () => {
    term?.write('\r\n\x1b[90m[session closed]\x1b[0m\r\n')
  }

  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(data)
    }
  })

  resizeObserver = new ResizeObserver(() => sendResize())
  resizeObserver.observe(termHostRef.value)
}

function cleanup() {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  if (ws) {
    ws.close()
    ws = null
  }
  if (term) {
    term.dispose()
    term = null
  }
  fitAddon = null
}

watch(() => [props.open, props.container?.id], ([isOpen]) => {
  if (isOpen) initTerminal()
  else cleanup()
})

onUnmounted(cleanup)
</script>

<template>
  <div v-if="open && container" class="drawer-backdrop">
    <div class="drawer-panel">
      <header class="drawer-head">
        <div class="drawer-title">Terminal · {{ container.name }}</div>
        <div class="drawer-tools">
          <select v-model="shell" class="shell-sel" @change="initTerminal">
            <option value="/bin/sh">/bin/sh</option>
            <option value="/bin/bash">/bin/bash</option>
          </select>
          <button class="btn small" @click="initTerminal">Reconnect</button>
          <button class="close-x" @click="emit('close')">×</button>
        </div>
      </header>
      <div ref="termHostRef" class="term-host"></div>
    </div>
  </div>
</template>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: 76;
  background: rgba(0, 0, 0, 0.55);
  backdrop-filter: blur(4px);
  display: flex;
  justify-content: flex-end;
}
.drawer-panel {
  width: min(820px, 96vw);
  height: 100%;
  background: #0b0f17;
  border-left: 1px solid rgba(255, 255, 255, 0.14);
  display: flex;
  flex-direction: column;
  color: #e2e8f0;
}
.drawer-head {
  padding: 12px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.drawer-title { font-size: 13px; font-weight: 600; }
.drawer-tools { display: flex; align-items: center; gap: 8px; }
.shell-sel {
  padding: 5px 8px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: #161d2d;
  color: #fff;
  font-size: 12px;
}
.btn.small {
  padding: 5px 10px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  background: rgba(255, 255, 255, 0.1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.close-x {
  background: none;
  border: none;
  color: #fff;
  font-size: 22px;
  cursor: pointer;
  line-height: 1;
}
.term-host {
  flex: 1;
  padding: 10px;
  overflow: hidden;
}
</style>
