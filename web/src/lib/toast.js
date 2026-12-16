import { reactive } from 'vue'

// App-wide toast stack, rendered by <ToastHost /> in App.vue.
// kinds: success | error | info | progress
export const toastState = reactive({ items: [] })

let seq = 0

// opts.replace: id of a toast (usually progress) that turns into this one in place.
function push(kind, message, opts = {}) {
  const fields = {
    kind,
    message,
    name: opts.name || '', // part of the message that is shortened when the line is full
    action: opts.action || null, // { label, fn }
    onClick: opts.onClick || null,
  }
  const old = opts.replace && toastState.items.find((t) => t.id === opts.replace)
  const id = old ? old.id : ++seq
  if (old) {
    clearTimeout(timers.get(id)?.handle)
    timers.delete(id)
    Object.assign(old, fields)
  } else {
    toastState.items.push(reactive({ id, ...fields }))
  }
  const ttl = opts.duration ?? (kind === 'success' || kind === 'info' ? 4000 : kind === 'error' ? 5000 : 0)
  if (ttl > 0) {
    timers.set(id, { remaining: ttl, started: Date.now(), handle: setTimeout(() => dismiss(id), ttl) })
  }
  return id
}

// Auto-dismiss timers; hovering a toast pauses its countdown.
const timers = new Map()

export function pauseToast(id) {
  const t = timers.get(id)
  if (!t || !t.handle) return
  clearTimeout(t.handle)
  t.handle = 0
  t.remaining = Math.max(1500, t.remaining - (Date.now() - t.started))
}

export function resumeToast(id) {
  const t = timers.get(id)
  if (!t || t.handle) return
  t.started = Date.now()
  t.handle = setTimeout(() => dismiss(id), t.remaining)
}

export function dismiss(id) {
  const t = timers.get(id)
  if (t) clearTimeout(t.handle)
  timers.delete(id)
  const i = toastState.items.findIndex((t) => t.id === id)
  if (i >= 0) toastState.items.splice(i, 1)
}

// Change the text of a toast that is still showing (e.g. progress counts).
export function updateToast(id, message) {
  const item = toastState.items.find((t) => t.id === id)
  if (item) item.message = message
}

// "Stopping web…" with the name "web" → ['Stopping ', 'web…', '']
// (a final … belongs to the name, or a shortened name would end in two)
export function splitName(message, name) {
  const at = name ? message.indexOf(name) : -1
  if (at < 0) return [message]
  const rest = message.slice(at + name.length)
  return rest === '…' ? [message.slice(0, at), `${name}…`, ''] : [message.slice(0, at), name, rest]
}

export const toast = {
  success: (msg, opts) => push('success', msg, opts),
  info: (msg, opts) => push('info', msg, opts),
  // Errors stay 5s (paused while hovered).
  error: (msg, opts) => push('error', msg, opts),
  // A sticky "working…" toast; end it with success / error and { replace: id }, or dismiss(id).
  progress: (msg, opts) => push('progress', msg, opts),
  update: updateToast,
  dismiss,
}
