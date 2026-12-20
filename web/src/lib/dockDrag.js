import { computed, ref } from 'vue'

export function moveItem(list, from, to) {
  const out = [...list]
  out.splice(to, 0, ...out.splice(from, 1))
  return out
}

/** How far (in slots) item i moves aside while the one at from is held over slot to. */
export function slotShift(i, from, to) {
  if (i > from && i <= to) return -1
  if (i < from && i >= to) return 1
  return 0
}

// Sorting the pinned Dock icons with the mouse. The icons keep their place in the page while
// one is dragged and only move by transform; the new order is applied when it is let go.
// ids: () => the sortable app ids in Dock order. onSort: (ids) => void
export function useDockDrag(ids, onSort) {
  const drag = ref(null) // { id, from, to, dx, step, dropping }
  const settling = ref(false) // the order changes: nothing may animate in that frame
  let stop = null

  function start(ev, id) {
    const list = ids()
    const from = list.indexOf(id)
    // Touch scrolls the Dock, and a long press opens the menu.
    if (ev.pointerType !== 'mouse' || ev.button !== 0 || from < 0 || list.length < 2 || stop) return
    const el = ev.currentTarget
    const x = ev.clientX

    const move = (e) => {
      if (!drag.value) {
        if (Math.abs(e.clientX - x) < 6) return // still a click
        const icons = [...el.parentElement.querySelectorAll('[data-sortable]')]
        if (icons.length < 2) return
        drag.value = { id, from, to: from, dx: 0, step: icons[1].offsetLeft - icons[0].offsetLeft, dropping: false }
        // Also gets the events over the page of an app, which would keep them.
        el.setPointerCapture(e.pointerId)
      }
      const { step } = drag.value
      const dx = Math.min((list.length - 1 - from) * step, Math.max(-from * step, e.clientX - x))
      drag.value = { ...drag.value, dx, to: from + Math.round(dx / step) }
    }
    const finish = (e) => {
      stop()
      if (!drag.value) return
      if (e.type === 'pointerup') {
        // The click that follows would open the app.
        const swallow = (c) => { c.stopPropagation(); c.preventDefault() }
        window.addEventListener('click', swallow, { capture: true, once: true })
        setTimeout(() => window.removeEventListener('click', swallow, { capture: true }), 0)
      }
      const to = e.type === 'pointerup' ? drag.value.to : from
      drag.value = { ...drag.value, to, dx: (to - from) * drag.value.step, dropping: true }
      setTimeout(() => {
        settling.value = true
        drag.value = null
        if (to !== from && ids().join() === list.join()) onSort(moveItem(list, from, to))
        requestAnimationFrame(() => requestAnimationFrame(() => { settling.value = false }))
      }, 170)
    }
    stop = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', finish)
      window.removeEventListener('pointercancel', finish)
      stop = null
    }
    // On the window: a quick move has left the icon before the first event.
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', finish)
    window.addEventListener('pointercancel', finish)
  }

  function styleOf(id) {
    const d = drag.value
    if (!d) return undefined
    if (id === d.id) return { transform: `translateX(${d.dx}px) scale(1.1)`, zIndex: 1, transition: d.dropping ? undefined : 'none' }
    const i = ids().indexOf(id)
    return { transform: `translateX(${i < 0 ? 0 : slotShift(i, d.from, d.to) * d.step}px)` }
  }

  return { start, styleOf, settling, dragging: computed(() => !!drag.value) }
}
