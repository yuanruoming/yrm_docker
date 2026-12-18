// What the Overview banner says about each container.

function exitCode(c) {
  const m = /Exited \((-?\d+)\)/.exec(c.status || '')
  return m ? Number(m[1]) : 0
}

const isUnhealthy = (c) => /\(unhealthy\)/.test(c.status || '')

/** Crashed, unhealthy or restarting. Stopped on purpose is fine whatever the exit code. */
export function isAbnormal(c) {
  if (c.state === 'dead' || c.state === 'restarting' || isUnhealthy(c)) return true
  return c.state === 'exited' && !c.manualStop && exitCode(c) !== 0
}

/** Often a start that failed, such as a port already in use. */
export const neverStarted = (c) => c.state === 'created'

export function issueText(c) {
  if (isUnhealthy(c)) return 'Unhealthy'
  if (c.state === 'restarting') return 'Restarting repeatedly'
  if (c.state === 'dead') return 'Dead'
  if (neverStarted(c)) return 'Created, never started'
  return `Crashed (exit code ${exitCode(c)})`
}

export function summarize(list) {
  const abnormal = list.filter(isAbnormal)
  const created = list.filter(neverStarted)
  const running = list.filter((c) => c.state === 'running').length
  const out = { issues: [...abnormal, ...created], running, total: list.length }
  if (abnormal.length) {
    const n = abnormal.length
    return { ...out, level: 'bad', title: 'Needs attention', detail: `${n} container${n > 1 ? 's' : ''} crashed or unhealthy.` }
  }
  if (created.length) {
    const n = created.length
    return { ...out, level: 'warn', title: 'Mostly healthy', detail: `${n} container${n > 1 ? 's were' : ' was'} never started.` }
  }
  let detail = 'No containers yet.'
  if (list.length) detail = running === list.length ? 'All containers are running.' : 'No containers have problems.'
  return { ...out, level: 'ok', title: 'Healthy', detail }
}

// ---- Home page of the phone layout ----

const needsStart = (p) => !p.total || p.running < p.total

/** One line for everything: { level: ok | warn | bad, text } */
export function homeStatus(projects, list) {
  const n = summarize(list).issues.length
  if (n) return { level: 'bad', text: `${n} container${n > 1 ? 's need' : ' needs'} attention` }
  const off = projects.filter(needsStart).length
  if (off) return { level: 'warn', text: `${off} project${off > 1 ? 's' : ''} not running` }
  return { level: 'ok', text: projects.length ? 'Everything is running' : 'No projects yet' }
}

/** Broken projects first, then stopped ones, then the rest by name. */
export function sortForHome(projects, containersOf) {
  const rank = (p) => (containersOf(p).some((c) => isAbnormal(c) || neverStarted(c)) ? 0 : needsStart(p) ? 1 : 2)
  return projects.map((p) => [rank(p), p]).sort(([a, p], [b, q]) => a - b || p.name.localeCompare(q.name)).map(([, p]) => p)
}

/** Rows shown before "View all": everything that is not running, filled up to `min`. */
export const homeRows = (sorted, min = 5) => Math.max(min, sorted.filter(needsStart).length)
