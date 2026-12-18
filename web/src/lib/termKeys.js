// Extra keys under the terminal on a phone.
export const KEYS = [
  { name: 'Esc', label: 'Esc' },
  { name: 'Tab', label: 'Tab' },
  { name: 'Ctrl', label: 'Ctrl' },
  { name: 'Left', label: '←' },
  { name: 'Up', label: '↑' },
  { name: 'Down', label: '↓' },
  { name: 'Right', label: '→' },
]

const ARROWS = { Up: 'A', Down: 'B', Right: 'C', Left: 'D' }

// appMode: programs such as vim ask for the other form of the arrow keys.
export function keyData(name, appMode = false, ctrl = false) {
  if (name === 'Esc') return '\x1b'
  if (name === 'Tab') return '\t'
  if (ctrl) return `\x1b[1;5${ARROWS[name]}`
  return (appMode ? '\x1bO' : '\x1b[') + ARROWS[name]
}

// "c" → Ctrl+C. Only single characters that have a Ctrl form; anything else stays as it is.
export function withCtrl(data) {
  if (data === ' ') return '\0'
  return /^[a-zA-Z[\\\]^_]$/.test(data) ? String.fromCharCode(data.toUpperCase().charCodeAt(0) & 31) : data
}
