import { reactive } from 'vue'

// Single app-wide confirm dialog state, rendered by <ConfirmDialog /> in App.vue.
export const confirmState = reactive({
  open: false,
  title: '',
  message: '',
  confirmText: 'Confirm',
  cancelText: 'Cancel',
  danger: false,
})

let pending = null

/**
 * Show the custom confirm dialog. Resolves true on confirm, false on cancel.
 * @param {{title?: string, message?: string, confirmText?: string, cancelText?: string, danger?: boolean}} opts
 */
export function confirmDialog(opts = {}) {
  if (pending) pending(false)
  Object.assign(confirmState, {
    title: opts.title || 'Are you sure?',
    message: opts.message || '',
    confirmText: opts.confirmText || 'Confirm',
    cancelText: opts.cancelText || 'Cancel',
    danger: !!opts.danger,
    open: true,
  })
  return new Promise((resolve) => {
    pending = resolve
  })
}

export function resolveConfirm(result) {
  confirmState.open = false
  const fn = pending
  pending = null
  if (fn) fn(result)
}
