// Pure helpers for Settings › Backup.

// What is remembered per project: { config, data, skip, extra }. New folders are included
// on their own (skip lists what was turned off), places outside the project folder are
// not (extra lists what was turned on).
export const newPick = () => ({ config: true, data: false, skip: [], extra: [] })

export const included = (part, pick) => !part.problem && (part.optional ? pick.extra.includes(part.id) : !pick.skip.includes(part.id))

export const chosenParts = (project, pick) => (pick.data ? project.parts.filter((p) => included(p, pick)) : [])

export const usableParts = (project) => project.parts.filter((p) => !p.problem)

// Ticking Data with nothing chosen takes everything in the project folder.
export function toggleData(project, pick) {
  if (pick.data) return { ...pick, data: false }
  const next = { ...pick, data: true }
  if (chosenParts(project, next).length) return next
  const own = usableParts(project).filter((p) => !p.optional)
  return own.length ? { ...next, skip: [] } : { ...next, extra: usableParts(project).map((p) => p.id) }
}

export function togglePart(project, pick, part) {
  const key = part.optional ? 'extra' : 'skip'
  // With Data off nothing is ticked: only this one is added.
  const base = pick.data ? pick : {
    ...pick,
    skip: project.parts.filter((p) => !p.optional).map((p) => p.id),
    extra: [],
  }
  const list = base[key].includes(part.id) ? base[key].filter((id) => id !== part.id) : [...base[key], part.id]
  const next = { ...base, [key]: list, data: true }
  return chosenParts(project, next).length ? next : { ...next, data: false, skip: [], extra: [] }
}

// Total size, or null while a size is missing (-1: could not be counted).
export function sizeOf(parts, sizes) {
  if (!sizes) return null
  return parts.reduce((sum, p) => (sum === null || !(sizes[p.id] >= 0) ? null : sum + sizes[p.id]), 0)
}

// '2 hours ago · 10 backups' for the backups of one project, newest first; '' without any.
export function lastText(own, ago) {
  if (!own.length) return ''
  const data = own.find((b) => b.parts.length)
  const when = data ? ago(data.created) : `YAML only, ${ago(own[0].created)}`
  return `${when} · ${own.length === 1 ? '1 backup' : `${own.length} backups`}`
}

// One row per project that has backups or is being backed up (items). Projects that were
// deleted come last.
export function groupBackups(projects, backups, items) {
  const rows = new Map()
  const row = (dir, name) => {
    if (!rows.has(dir)) rows.set(dir, { dir, name, gone: !projects.some((p) => p.dir === dir), backups: [], item: null })
    return rows.get(dir)
  }
  for (const p of projects) if (backups.some((b) => b.dir === p.dir) || items.some((i) => i.dir === p.dir)) row(p.dir, p.name)
  for (const b of backups) row(b.dir, b.project).backups.push(b)
  for (const i of items) row(i.dir, i.name).item = i
  return [...rows.values()]
}

// What the chosen projects have to expect; '' when none is stopped.
export function stopNote(chosen) {
  const stops = chosen.filter((c) => c.parts.length && c.project.running).map((c) => c.project.name)
  if (!stops.length) return ''
  return stops.length === 1
    ? `${stops[0]} is stopped while its data is packed, then started again.`
    : `Stopped one after another while their data is packed, then started again: ${stops.join(', ')}.`
}

export function contentsOf(backup) {
  return [backup.config ? 'YAML + .env' : '', ...backup.parts].filter(Boolean).join(' · ')
}

const STATES = { waiting: 'Waiting', preparing: 'Preparing…', stopping: 'Stopping…', starting: 'Starting…', saving: 'Saving…', done: 'Done', failed: 'Failed', canceled: 'Canceled' }

export function stateText(item) {
  const busy = { checking: 'Checking', packing: 'Packing', unpacking: 'Unpacking' }[item.state]
  if (!busy) return STATES[item.state] || ''
  return item.total ? `${busy} ${Math.min(99, Math.floor((item.done / item.total) * 100))}%` : `${busy}…`
}
