// Replace the browser's validation bubbles ("Please fill out this field") with a red field.
// Constraint validation still blocks the submit; we only cancel the native popup,
// mark every invalid field and focus the first one. Typing clears the mark.
let focused = false

export function installFormValidation() {
  document.addEventListener('invalid', (e) => {
    e.preventDefault()
    const el = e.target
    el.classList.add('is-invalid')
    if (!focused) {
      focused = true
      el.focus()
      setTimeout(() => { focused = false })
    }
  }, true)
  const clear = (e) => {
    const el = e.target
    if (el?.classList?.contains('is-invalid') && el.checkValidity()) el.classList.remove('is-invalid')
  }
  document.addEventListener('input', clear, true)
  document.addEventListener('change', clear, true)
}
