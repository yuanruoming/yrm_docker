import { reactive, ref } from 'vue'
import { apiFetch } from './api'
import { toast } from './toast'

// Build info of the running yrm_docker (Settings › About).
export const about = ref(null)
let loading = null

export function loadAbout(force = false) {
  if ((about.value && !force) || loading) return loading
  loading = apiFetch('/api/about')
    .then((v) => { about.value = v })
    .catch(() => {})
    .finally(() => { loading = null })
  return loading
}

// "v1.0.0-beta.1 (0977717)" → { tag, commit }
function parse(label) {
  const m = /^(.*?)(?: \(([0-9a-f]+)\))?$/.exec(label || '')
  return { tag: m?.[1] || '', commit: m?.[2] || '' }
}

export function versionLabel(v) {
  if (!v) return ''
  return v.commit ? `${v.version} (${v.commit})` : v.version
}

// Newer image of yrm_docker itself; asked only when the button is pressed.
// next: null = not asked, otherwise { available, version, name, dir, file }.
export const update = reactive({ checking: false, next: null })

export async function checkForUpdate() {
  update.checking = true
  try {
    update.next = await apiFetch('/api/about/update-check', { method: 'POST' })
  } catch (e) {
    update.next = null
    toast.error(`Check failed: ${e.message}`)
  } finally {
    update.checking = false
  }
}

// What changed between two builds, as short as possible: "0977717 → 1a2b3c4"
// when only the commit moved, the release tags when those moved.
export function versionChange(from, to) {
  const a = parse(from)
  const b = parse(to)
  if (from === to) return ''
  if (a.tag === b.tag && a.commit && b.commit) return `${a.commit} → ${b.commit}`
  return a.tag === b.tag ? `${from} → ${to}` : `${a.tag} → ${b.tag}`
}

// The page reloads after a self-update; the result toast is shown after the reload.
const KEY = 'yrm_update_result'
export function rememberUpdateResult(msg) {
  try { sessionStorage.setItem(KEY, msg) } catch { /* private mode */ }
}
export function takeUpdateResult() {
  try {
    const msg = sessionStorage.getItem(KEY)
    sessionStorage.removeItem(KEY)
    if (msg) update.next = { available: false } // it just got the newest image
    return msg
  } catch {
    return null
  }
}
