import { reactive } from 'vue'

// One shared popup menu (right-click menus and ••• buttons), rendered by <MenuHost /> in App.vue.
// item: { label, icon?, danger?, disabled?, hint?, action: () => void } or { sep: true }
export const menuState = reactive({
  open: false,
  x: 0,
  y: 0,
  // When anchored to a button, the menu aligns to its bottom-right edge.
  anchor: null,
  items: [],
})

function clean(items) {
  // Drop leading/trailing/double separators produced by conditional items.
  const out = []
  for (const it of items.filter(Boolean)) {
    if (it.sep && (!out.length || out[out.length - 1].sep)) continue
    out.push(it)
  }
  while (out.length && out[out.length - 1].sep) out.pop()
  return out
}

export function openMenuAt(x, y, items) {
  Object.assign(menuState, { open: true, x, y, anchor: null, items: clean(items) })
}

export function openMenuForAnchor(el, items) {
  Object.assign(menuState, { open: true, x: 0, y: 0, anchor: el, items: clean(items) })
}

// Use as a contextmenu handler: openContextMenu(event, items).
export function openContextMenu(ev, items) {
  ev.preventDefault()
  ev.stopPropagation()
  openMenuAt(ev.clientX, ev.clientY, items)
}

export function closeMenu() {
  menuState.open = false
  menuState.anchor = null
}
