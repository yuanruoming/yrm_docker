import { ref } from 'vue'
import { apiFetch } from './api'
import { confirmDialog } from './confirm'
import { portUrl } from './serverAddress'
import { toast } from './toast'

// Bumped whenever apps change, so App.vue loads them again.
export const appsChanged = ref(0)

// Resolves to true when the app is gone.
export async function deleteApp(app) {
  if (!(await confirmDialog({
    title: 'Delete app?',
    message: `"${app.name}" will be removed from your home page.`,
    confirmText: 'Delete',
    danger: true,
  }))) return false
  try {
    await apiFetch(`/api/apps/${app.id}`, { method: 'DELETE' })
  } catch (e) {
    toast.error(`Could not delete ${app.name}: ${e.message}`, { name: app.name })
    return false
  }
  toast.success(`${app.name} deleted`, { name: app.name })
  appsChanged.value++
  return true
}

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

// Fetch the best icon (site → icon library) and the page title. Never throws.
// container: linked container name, lets the server reach the app over the Docker network.
export async function lookupIcon(url, name, image, container = '') {
  try {
    return await apiFetch('/api/icons/fetch', { method: 'POST', body: JSON.stringify({ url, name, image, container }) })
  } catch (e) {
    return { icon: '', title: '', error: e.message }
  }
}

// Create home apps for containers that serve a web page.
// Skips containers without a web port and ones already linked to an app.
// address: { container, url } gives one container its own address; it needs no web port.
// Not pinned: the Launchpad has them, and the Dock shows an app while it is open.
// Returns { created: [app], skipped: [{ name, reason }] } and shows one toast with Undo.
export async function addContainersToHome(list, { silentWhenNone = false, builtInWindow = false, address = null } = {}) {
  const created = []
  const skipped = []
  let existing = []
  try {
    existing = (await apiFetch('/api/bootstrap')).apps || []
  } catch { /* treat as none */ }
  const linked = new Set(existing.map((a) => (a.dockerContainer || '').toLowerCase()).filter(Boolean))

  // 1. Create the apps right away (placeholder icon), so they appear immediately.
  const pending = []
  for (const c of list) {
    const port = webPort(c)
    const own = address?.container === c.name ? address.url : ''
    if (!port && !own) { skipped.push({ name: c.name, reason: 'no web port' }); continue }
    if (linked.has(c.name.toLowerCase())) { skipped.push({ name: c.name, reason: 'already on Home' }); continue }

    const url = own || portUrl(port)
    // The icon comes from the container: the domain may not work yet, or show the proxy's page.
    const iconUrl = port ? portUrl(port) : `http://${c.name}`
    const base = c.composeService || c.name
    try {
      const app = await apiFetch('/api/apps', {
        method: 'POST',
        body: JSON.stringify({
          name: prettyName(base),
          url,
          icon: '🌐',
          pinned: false,
          builtInWindow,
          sortOrder: 0,
          dockerContainer: c.name,
        }),
      })
      created.push(app)
      pending.push({ app, c, base, iconUrl })
      linked.add(c.name.toLowerCase())
    } catch (e) {
      skipped.push({ name: c.name, reason: e.message })
    }
  }
  if (created.length) appsChanged.value++

  // 2. Fill in icons (and a better name for generic services) in the background.
  Promise.all(pending.map(async ({ app, c, base, iconUrl }) => {
    const found = await lookupIcon(iconUrl, base, c.image, c.name)
    const name = GENERIC.has(base.toLowerCase()) && found.title ? found.title : app.name
    if (!found.icon && name === app.name) return
    Object.assign(app, { icon: found.icon || app.icon, name })
    try {
      await apiFetch(`/api/apps/${app.id}`, { method: 'PUT', body: JSON.stringify(app) })
    } catch { /* keep the placeholder */ }
  })).then(() => { if (pending.length) appsChanged.value++ })

  if (created.length) {
    const names = created.map((a) => a.name).join(', ')
    toast.success(`Added to Home: ${names}`, {
      duration: 8000,
      action: { label: 'Undo', fn: () => undoCreated(created) },
    })
  } else if (!silentWhenNone) {
    const why = skipped[0]?.reason === 'already on Home' ? 'Already on Home' : 'No web port is published'
    toast.info(why)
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
