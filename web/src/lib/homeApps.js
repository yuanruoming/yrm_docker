import { ref } from 'vue'
import { apiFetch } from './api'
import { toast } from './toast'

// Bumped whenever apps are created outside the Settings window (Docker → Add to Home),
// so the home page reloads its Dock / Launchpad.
export const appsChanged = ref(0)

// Container ports that are databases / brokers, not web pages.
const NON_WEB_PORTS = new Set([
  1433, 1521, 1883, 2181, 3306, 5432, 5672, 5984, 6379, 8086, 9042, 9092, 9200, 9300, 11211, 27017, 33060,
])

// Generic service names: the page <title> is a better app name for these.
const GENERIC = new Set(['app', 'web', 'server', 'frontend', 'ui', 'main', 'service', 'site', 'www', 'http', 'nginx'])

// First published TCP port that looks like a web page, or ''.
export function webPort(c) {
  for (const p of c.ports || []) {
    const m = /^(\d+)→(\d+)\/tcp$/.exec(p)
    if (!m) continue
    if (NON_WEB_PORTS.has(Number(m[1])) || NON_WEB_PORTS.has(Number(m[2]))) continue
    return m[1]
  }
  return ''
}

// "uptime-kuma" → "Uptime Kuma"
export function prettyName(s) {
  return (s || '')
    .replace(/[-_.]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/\b\w/g, (ch) => ch.toUpperCase())
}

export function appUrlFor(port) {
  // Services publish plain HTTP on their port; the panel itself may sit behind HTTPS.
  return `http://${window.location.hostname}:${port}`
}

// Fetch the best icon (site → icon library) and the page title. Never throws.
export async function lookupIcon(url, name, image) {
  try {
    return await apiFetch('/api/icons/fetch', { method: 'POST', body: JSON.stringify({ url, name, image }) })
  } catch (e) {
    return { icon: '', title: '', error: e.message }
  }
}

// Create home apps for containers that serve a web page.
// Skips containers without a web port and ones already linked to an app.
// Returns { created: [app], skipped: [{ name, reason }] } and shows one toast with Undo.
export async function addContainersToHome(list, { silentWhenNone = false } = {}) {
  const created = []
  const skipped = []
  let existing = []
  try {
    existing = (await apiFetch('/api/bootstrap')).apps || []
  } catch { /* treat as none */ }
  const linked = new Set(existing.map((a) => (a.dockerContainer || '').toLowerCase()).filter(Boolean))

  for (const c of list) {
    const port = webPort(c)
    if (!port) { skipped.push({ name: c.name, reason: 'no web port' }); continue }
    if (linked.has(c.name.toLowerCase())) { skipped.push({ name: c.name, reason: 'already on Home' }); continue }

    const url = appUrlFor(port)
    const base = c.composeService || c.name
    const found = await lookupIcon(url, base, c.image)
    const name = GENERIC.has(base.toLowerCase()) && found.title ? found.title : prettyName(base)
    try {
      const app = await apiFetch('/api/apps', {
        method: 'POST',
        body: JSON.stringify({
          name,
          url,
          icon: found.icon || '🌐',
          pinned: true,
          openNewTab: true,
          sortOrder: 0,
          dockerContainer: c.name,
        }),
      })
      created.push(app)
      linked.add(c.name.toLowerCase())
    } catch (e) {
      skipped.push({ name: c.name, reason: e.message })
    }
  }

  if (created.length) {
    appsChanged.value++
    const names = created.map((a) => a.name).join(', ')
    toast.success(`Added to Home: ${names}`, {
      duration: 8000,
      action: { label: 'Undo', fn: () => undoCreated(created) },
    })
  } else if (!silentWhenNone) {
    const why = skipped[0]?.reason === 'already on Home' ? 'It is already on Home.' : 'No web port is published.'
    toast.info(`Nothing to add. ${why}`)
  }
  return { created, skipped }
}

async function undoCreated(apps) {
  for (const a of apps) {
    try {
      await apiFetch(`/api/apps/${a.id}`, { method: 'DELETE' })
    } catch { /* already gone */ }
  }
  appsChanged.value++
  toast.success('Removed from Home')
}
