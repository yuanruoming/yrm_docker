// The browser's validation bubbles ("Please fill out this field") never show.
// Constraint validation still blocks the submit; the first empty / malformed field
// just gets the cursor. The field itself is the hint: no popup, no red frame.
let focused = false

export function installFormValidation() {
  document.addEventListener('invalid', (e) => {
    e.preventDefault()
    if (focused) return
    focused = true
    e.target.focus()
    setTimeout(() => { focused = false })
  }, true)
}
