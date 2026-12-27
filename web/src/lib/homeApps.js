import { ref } from 'vue'
import { apiFetch } from './api'
import { confirmDialog } from './confirm'
import { portUrl } from './serverAddress'
import { toast } from './toast'
import { hostWebPorts, webPort } from './webPort'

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

// Generic service names: the page <title> is a better app name for these.
const GENERIC = new Set(['app', 'web', 'server', 'frontend', 'ui', 'main', 'service', 'site', 'www', 'http', 'nginx'])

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

const noIcon = (app) => ['', '🌐'].includes((app.icon || '').trim())
const filling = new Set() // app ids

// Look for an icon for an app that has none, in the background: after saving it, and each
// time it is opened, because its domain may have started to work since.
export async function fillIcon(app) {
  if (!noIcon(app) || filling.has(app.id)) return
  filling.add(app.id)
  try {
    const { icon } = await lookupIcon(app.url, app.name, '', app.dockerContainer)
    if (!icon) return
    // The search takes seconds: the app may have been edited or deleted meanwhile.
    const now = (await apiFetch('/api/bootstrap')).apps?.find((a) => a.id === app.id)
    if (!now || !noIcon(now) || now.url !== app.url) return
    await apiFetch(`/api/apps/${app.id}`, { method: 'PUT', body: JSON.stringify({ ...now, icon }) })
    appsChanged.value++
  } catch { /* the next time it is opened */ } finally {
    filling.delete(app.id)
  }
}

// Create home apps for containers that serve a web page.
// Skips containers without a web port and ones already linked to an app.
// address: { container, url } gives one container its own address; it needs no web port.
// named: { container, name } is the name the user chose for one container.
// Not pinned by default: the Launchpad has them, and the Dock shows an app while it is open.
// Returns { created: [app], skipped: [{ name, reason }] } and shows one toast: Undo, or why nothing was added.
export async function addContainersToHome(list, { builtInWindow = false, pinned = false, address = null, named = null } = {}) {
  const created = []
  const skipped = []
  let existing = []
  try {
    existing = (await apiFetch('/api/bootstrap')).apps || []
  } catch { /* treat as none */ }
  const linked = new Set(existing.map((a) => (a.dockerContainer || '').toLowerCase()).filter(Boolean))

  // 1. Create the apps right away (placeholder icon), so they appear immediately.
  const pending = []
  const guessed = new Map() // app id → port, one of several: the toast shows it
  for (const c of list) {
    const port = webPort(c)
    const own = address?.container === c.name ? address.url : ''
    if (!port && !own) { skipped.push({ name: c.name, reason: 'no web port' }); continue }
    if (linked.has(c.name.toLowerCase())) { skipped.push({ name: c.name, reason: 'already on Home' }); continue }

    const url = own || portUrl(port)
    // The icon comes from the container: the domain may not work yet, or show the proxy's page.
    const iconUrl = port ? portUrl(port) : `http://${c.name}`
    const base = c.composeService || c.name
    const chosen = named?.container === c.name ? named.name : ''
    try {
      const app = await apiFetch('/api/apps', {
        method: 'POST',
        body: JSON.stringify({
          name: chosen || prettyName(base),
          url,
          icon: '🌐',
          pinned,
          builtInWindow,
          dockerContainer: c.name,
        }),
      })
      created.push(app)
      const choices = hostWebPorts(c)
      if (!own && choices.length > 1 && port === choices[0]) guessed.set(app.id, port)
      pending.push({ app, c, base, iconUrl, chosen })
      linked.add(c.name.toLowerCase())
    } catch (e) {
      skipped.push({ name: c.name, reason: e.message })
    }
  }
  if (created.length) appsChanged.value++

  // 2. Fill in icons (and a better name for generic services) in the background.
  Promise.all(pending.map(async ({ app, c, base, iconUrl, chosen }) => {
    const found = await lookupIcon(iconUrl, base, c.image, c.name)
    const name = !chosen && GENERIC.has(base.toLowerCase()) && found.title ? found.title : app.name
    if (!found.icon && name === app.name) return
    Object.assign(app, { icon: found.icon || app.icon, name })
    try {
      await apiFetch(`/api/apps/${app.id}`, { method: 'PUT', body: JSON.stringify(app) })
    } catch { /* keep the placeholder */ }
  })).then(() => { if (pending.length) appsChanged.value++ })

  if (created.length) {
    const names = created.map((a) => (guessed.has(a.id) ? `${a.name} (port ${guessed.get(a.id)})` : a.name)).join(', ')
    toast.success(`Added to Home: ${names}`, {
      duration: 8000,
      action: { label: 'Undo', fn: () => undoCreated(created) },
    })
  } else {
    // A database next to the web service is no news: the most telling reason wins.
    const { reason } = skipped.find((s) => s.reason !== 'no web port') || { reason: 'no web port' }
    if (reason === 'already on Home') toast.info('Already on Home')
    else if (reason === 'no web port') toast.info('Not added to Home: no web port found')
    else toast.error(`Could not add to Home: ${reason}`)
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
