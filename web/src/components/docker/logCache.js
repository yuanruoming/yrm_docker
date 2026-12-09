// In-memory log cache per container (lives until the page is reloaded).
// Reopening a log view shows the cached lines at once and only asks the
// server for what came after the last cached line (?since=).

const MAX_PER_CONTAINER = 1000
const cache = new Map() // id -> { lines: [{ t, key, text }], lastKey }

// "2026-12-10T08:00:00.123456789Z message" → { t, key, text }
// key: fixed-width "seconds.nanoseconds", comparable as a string and usable as ?since=.
export function parseLogLine(raw) {
  const m = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.(\d+))?(Z|[+-]\d\d:\d\d)\s?(.*)$/.exec(raw)
  if (!m) return { t: Date.now(), key: '', text: raw }
  const ms = Date.parse(m[1] + m[3])
  if (Number.isNaN(ms)) return { t: Date.now(), key: '', text: raw }
  const frac = (m[2] || '').padEnd(9, '0').slice(0, 9)
  const secs = Math.floor(ms / 1000)
  return { t: ms + Number(frac.slice(0, 3)), key: `${String(secs).padStart(12, '0')}.${frac}`, text: m[4] }
}

export function sinceParam(key) {
  return key.replace(/^0+(?=\d)/, '')
}

export function cachedLines(id) {
  return cache.get(id)?.lines || []
}

export function lastKey(id) {
  return cache.get(id)?.lastKey || ''
}

export function appendCache(id, entries) {
  let c = cache.get(id)
  if (!c) {
    c = { lines: [], lastKey: '' }
    cache.set(id, c)
  }
  for (const e of entries) {
    c.lines.push({ t: e.t, key: e.key, text: e.text })
    if (e.key && e.key > c.lastKey) c.lastKey = e.key
  }
  if (c.lines.length > MAX_PER_CONTAINER) c.lines.splice(0, c.lines.length - MAX_PER_CONTAINER)
}
