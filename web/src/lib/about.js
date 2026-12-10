import { ref } from 'vue'
import { apiFetch } from './api'

// Build info of the running yrm_docker (Settings › About, the "This app" card).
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

// What changed between two builds, as short as possible: "0977717 → 1a2b3c4"
// when only the commit moved, the full labels when the release tag moved too.
export function versionChange(from, to) {
  const a = parse(from)
  const b = parse(to)
  if (from === to) return ''
  if (a.tag === b.tag && a.commit && b.commit) return `${a.commit} → ${b.commit}`
  return `${from} → ${to}`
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
    return msg
  } catch {
    return null
  }
}
