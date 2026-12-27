// Pure helpers for Settings › Backup and Docker › Compose › Import.

// What is chosen per project: { on, data, skip, extra }. The compose file and .env always
// come along. skip lists the folders and volumes that were turned off; places outside the
// project folder are only taken when turned on (extra).
export const newPick = () => ({ on: false, data: false, skip: [], extra: [] })

export const included = (part, pick) => !part.problem && (part.optional ? pick.extra.includes(part.id) : !pick.skip.includes(part.id))

export const chosenParts = (project, pick) => (pick.on && pick.data ? project.parts.filter((p) => included(p, pick)) : [])

export const usableParts = (project) => project.parts.filter((p) => !p.problem)
const ownParts = (project) => usableParts(project).filter((p) => !p.optional)

// Ticking a project takes its data too, but nothing outside its folder.
export function toggleProject(project, pick) {
  return { ...newPick(), on: !pick.on, data: !pick.on && ownParts(project).length > 0 }
}

// Ticking Data with nothing chosen takes everything in the project folder.
export function toggleData(project, pick) {
  if (pick.data) return { ...pick, data: false }
  const next = { ...pick, on: true, data: true }
  if (chosenParts(project, next).length) return next
  return ownParts(project).length ? { ...next, skip: [] } : { ...next, extra: usableParts(project).map((p) => p.id) }
}

export function togglePart(project, pick, part) {
  const key = part.optional ? 'extra' : 'skip'
  // With Data off nothing is ticked: only this one is added.
  const base = pick.data ? pick : { ...pick, skip: project.parts.filter((p) => !p.optional).map((p) => p.id), extra: [] }
  const list = base[key].includes(part.id) ? base[key].filter((id) => id !== part.id) : [...base[key], part.id]
  const next = { ...base, [key]: list, on: true, data: true }
  return chosenParts(project, next).length ? next : { ...next, data: false, skip: [], extra: [] }
}

// Total size, or null while a size is missing (-1: could not be counted).
export function sizeOf(parts, sizes) {
  if (!sizes) return null
  return parts.reduce((sum, p) => (sum === null || !(sizes[p.id] >= 0) ? null : sum + sizes[p.id]), 0)
}

const STATES = { waiting: 'Waiting', preparing: 'Preparing…', stopping: 'Stopping…', starting: 'Starting…', saving: 'Saving…', done: 'Done', failed: 'Failed', canceled: 'Canceled' }

export function stateText(item) {
  const busy = { checking: 'Checking', packing: 'Packing', unpacking: 'Unpacking' }[item.state]
  if (!busy) return STATES[item.state] || ''
  return item.total ? `${busy} ${Math.min(99, Math.floor((item.done / item.total) * 100))}%` : `${busy}…`
}

// Which item a job is at, and how far the whole of it is (0 to 1).
export function jobProgress(items) {
  const ended = items.filter((i) => ['done', 'failed', 'canceled'].includes(i.state)).length
  const item = items.find((i) => !['done', 'failed', 'canceled', 'waiting'].includes(i.state)) || items[Math.min(ended, items.length - 1)]
  const part = item.total ? Math.min(1, item.done / item.total) : 0
  return { item, number: Math.min(ended + 1, items.length), part: Math.min(1, (ended + (ended < items.length ? part : 0)) / items.length) }
}

export const nameList = (names) => (names.length > 3 ? `${names.slice(0, 2).join(', ')} +${names.length - 2}` : names.join(', '))

export const WEEK = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].map((name, i) => ({ name, day: (i + 1) % 7 }))
export const DAY_SETS = [
  { name: 'Every day', days: [0, 1, 2, 3, 4, 5, 6] },
  { name: 'Weekdays', days: [1, 2, 3, 4, 5] },
  { name: 'Weekends', days: [0, 6] },
]
export const daysName = (days) => DAY_SETS.find((s) => s.days.length === days.length && s.days.every((d) => days.includes(d)))?.name || ''

export function toggleDay(days, day) {
  const next = days.includes(day) ? days.filter((d) => d !== day) : [...days, day].sort()
  return next.length ? next : days
}

export const newSchedule = () => ({ id: '', on: true, days: [...DAY_SETS[0].days], time: '04:00', keep: 7 })
export const scheduleTitle = (s) => `${daysName(s.days) || WEEK.filter((d) => s.days.includes(d.day)).map((d) => d.name).join(', ')} ${s.time}`
export const scheduleText = (s) => `${nameList(s.projects.map((p) => p.name))} · ${s.on ? `Keep ${s.keep}` : 'Paused'}`

export const schedulePick = (p) => ({ on: true, data: p.data, skip: p.skip || [], extra: p.extra || [] })
// A place that is gone cannot be unticked, and would make every backup fail.
export const scheduleProject = (project, { data, skip, extra }) => ({
  dir: project.dir, name: project.name, data, skip,
  extra: project.deleted ? extra : extra.filter((id) => project.parts.some((p) => p.id === id)),
})

// When the next backup runs, in seconds, or 0.
export const nextRun = (schedules) => schedules.reduce((min, s) => (s.on && (!min || s.next < min) ? s.next : min), 0)

// The line at the top of Overview. failed: project folder → { name, error }. Only a scheduled
// backup that worked makes it green: files in the folder say nothing about how it went.
export function backupState({ folder = {}, failed, saved, schedules = [], runs = [] }) {
  const { path, problem } = folder
  if (problem) return { state: 'failed', title: 'Folder unavailable', text: problem === 'Folder unavailable' ? path : problem }
  const list = Object.values(failed)
  if (list.length === 1) return { state: 'failed', title: `${list[0].name} failed`, text: list[0].error }
  if (list.length) return { state: 'failed', title: `${list.length} projects failed`, text: list.map((f) => `${f.name}: ${f.error}`).join('\n') }
  const none = (title, text = '') => ({ state: 'none', title, text })
  if (!saved) return none('No backups yet')
  if (!schedules.length) return none('No schedule')
  if (!schedules.some((s) => s.on)) return none('Schedules paused')
  const last = runs.find((r) => r.kind === 'schedule')
  if (!last) return none('No scheduled backup yet')
  if (last.state === 'skipped') return none('Last scheduled backup skipped', last.reason)
  if (last.state === 'canceled') return none('Last scheduled backup canceled')
  return { state: 'done', title: 'All backups succeeded', text: '' }
}

export function runText(run) {
  if (run.failed?.length) return run.failed.map((f) => `${f.name}: ${f.error}`).join('\n')
  return run.reason ? `${nameList(run.names)} · ${run.reason}` : nameList(run.names)
}

// 'Today 14:32', 'Yesterday 04:00', 'Tomorrow 04:00', 'Dec 20 03:00', with the year when it is another one.
export function dayTime(seconds, now = Date.now()) {
  const d = new Date(seconds * 1000)
  const today = new Date(now)
  const pad = (n) => String(n).padStart(2, '0')
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const days = Math.round((new Date(today.getFullYear(), today.getMonth(), today.getDate()) - new Date(d.getFullYear(), d.getMonth(), d.getDate())) / 86400000)
  if (days === 0) return `Today ${time}`
  if (days === 1) return `Yesterday ${time}`
  if (days === -1) return `Tomorrow ${time}`
  const year = d.getFullYear() === today.getFullYear() ? '' : ` ${d.getFullYear()}`
  return `${d.toLocaleString('en-US', { month: 'short' })} ${d.getDate()}${year} ${time}`
}

// What the import dialog lists: the folders in the backup folder, or the files in one.
export function importRows(backups, root, open, query) {
  const base = root.replace(/\/+$/, '')
  const inside = (b) => b.path.slice(base.length + 1).split('/')
  if (open) return backups.filter((b) => inside(b).length === 2 && inside(b)[0] === open).map((b) => ({ name: inside(b)[1], backup: b }))
  const q = query.trim().toLowerCase()
  const folders = new Set(backups.filter((b) => inside(b).length === 2).map((b) => inside(b)[0]))
  const files = backups.filter((b) => inside(b).length === 1).map((b) => ({ name: inside(b)[0], backup: b }))
  return [...[...folders].sort((a, b) => a.localeCompare(b)).map((name) => ({ name, folder: true })), ...files]
    .filter((r) => r.name.toLowerCase().includes(q))
}
