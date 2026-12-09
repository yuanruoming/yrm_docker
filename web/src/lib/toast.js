import { reactive } from 'vue'

// App-wide toast stack, rendered by <ToastHost /> in App.vue.
// kinds: success | error | info | progress
export const toastState = reactive({ items: [] })

let seq = 0

function push(kind, message, opts = {}) {
  const id = ++seq
  const item = reactive({
    id,
    kind,
    message,
    action: opts.action || null, // { label, fn }
    onClick: opts.onClick || null,
  })
  toastState.items.push(item)
  const ttl = opts.duration ?? (kind === 'success' || kind === 'info' ? 4000 : 0)
  if (ttl > 0) setTimeout(() => dismiss(id), ttl)
  return id
}

export function dismiss(id) {
  const i = toastState.items.findIndex((t) => t.id === id)
  if (i >= 0) toastState.items.splice(i, 1)
}

export const toast = {
  success: (msg, opts) => push('success', msg, opts),
  info: (msg, opts) => push('info', msg, opts),
  // Errors stay until dismissed.
  error: (msg, opts) => push('error', msg, opts),
  // A sticky "working…" toast; call dismiss(id) when done.
  progress: (msg, opts) => push('progress', msg, opts),
  dismiss,
}
