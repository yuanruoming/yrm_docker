import { ref } from 'vue'

// The apps open in the built-in window, one tab each. Kept for this browser tab only, so a
// refresh of the panel brings the tabs back; an app loads again once its tab is selected.
const KEY = 'yrm_docker_app_tabs'

function restore() {
  try {
    const s = JSON.parse(globalThis.sessionStorage?.getItem(KEY) || '{}')
    const ids = Array.isArray(s.ids) ? s.ids : []
    return { tabs: ids.map((id) => ({ id, loaded: false })), active: ids.includes(s.active) ? s.active : ids[0] || 0 }
  } catch {
    return { tabs: [], active: 0 }
  }
}

const saved = restore()
export const tabs = ref(saved.tabs) // [{ id: app id, loaded }]; loaded = has been selected
export const activeTab = ref(saved.active)

function save() {
  try {
    globalThis.sessionStorage?.setItem(KEY, JSON.stringify({ ids: tabs.value.map((t) => t.id), active: activeTab.value }))
  } catch { /* storage is off: tabs are just not restored */ }
}

export const hasTab = (id) => tabs.value.some((t) => t.id === id)

/** Selects the app's tab, adding it when there is none. */
export function selectTab(id) {
  if (!hasTab(id)) tabs.value.push({ id, loaded: true })
  else tabs.value.find((t) => t.id === id).loaded = true
  activeTab.value = id
  save()
}

/** Closes one tab; the one to its right (else left) takes over. */
export function closeTab(id) {
  const i = tabs.value.findIndex((t) => t.id === id)
  if (i < 0) return
  tabs.value.splice(i, 1)
  if (activeTab.value !== id) return save()
  const next = tabs.value[i] || tabs.value[i - 1]
  if (next) selectTab(next.id)
  else closeAllTabs()
}

export function closeAllTabs() {
  tabs.value = []
  activeTab.value = 0
  save()
}

/** Drops tabs whose app is gone or can no longer be embedded. keep: (id) => boolean */
export function pruneTabs(keep) {
  const gone = tabs.value.filter((t) => !keep(t.id)).map((t) => t.id)
  if (!gone.length) return
  tabs.value = tabs.value.filter((t) => !gone.includes(t.id))
  // Not selected: that would load a restored tab nobody has asked for.
  if (gone.includes(activeTab.value)) activeTab.value = tabs.value[0]?.id || 0
  save()
}
