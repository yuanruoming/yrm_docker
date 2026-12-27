import { test } from 'node:test'
import assert from 'node:assert/strict'
import { backupState, chosenParts, daysName, dayTime, importRows, jobProgress, newPick, newSchedule, nextRun, runText, schedulePick, scheduleProject, scheduleText, scheduleTitle, sizeOf, stateText, toggleData, toggleDay, togglePart, toggleProject } from './backup.js'

const project = {
  dir: '/docker/a',
  parts: [
    { id: 'folder:data', label: 'data' },
    { id: 'volume:pg', label: 'pg' },
    { id: 'mount:/data/media', label: '/data/media', optional: true },
    { id: 'mount:/opt/x', label: '/opt/x', optional: true, problem: 'Not visible' },
  ],
}
const ids = (pick) => chosenParts(project, pick).map((p) => p.id)

test('ticking a project takes its own data', () => {
  assert.deepEqual(ids(newPick()), [])
  const on = toggleProject(project, newPick())
  assert.deepEqual(ids(on), ['folder:data', 'volume:pg'])
  assert.deepEqual(toggleProject(project, on), newPick())
  assert.equal(toggleProject({ parts: [] }, newPick()).data, false)
  assert.equal(toggleProject({ parts: [project.parts[2]] }, newPick()).data, false)
})

test('data on and off', () => {
  const on = toggleData(project, newPick())
  assert.equal(on.on, true)
  assert.deepEqual(ids(on), ['folder:data', 'volume:pg'])
  const off = toggleData(project, on)
  assert.equal(off.on, true)
  assert.deepEqual(ids(off), [])
})

test('single parts', () => {
  let pick = togglePart(project, newPick(), project.parts[1])
  assert.equal(pick.on, true)
  assert.deepEqual(ids(pick), ['volume:pg'])
  pick = togglePart(project, pick, project.parts[2])
  assert.deepEqual(ids(pick), ['volume:pg', 'mount:/data/media'])
  pick = togglePart(project, togglePart(project, pick, project.parts[1]), project.parts[2])
  assert.equal(pick.data, false)
  assert.equal(pick.on, true)
  assert.deepEqual(ids(toggleData(project, pick)), ['folder:data', 'volume:pg'])
})

test('a project with only outside data', () => {
  const p = { parts: [project.parts[2]] }
  assert.equal(chosenParts(p, toggleData(p, newPick())).length, 1)
})

test('sizes', () => {
  assert.equal(sizeOf(project.parts.slice(0, 2), { 'folder:data': 5, 'volume:pg': 7 }), 12)
  assert.equal(sizeOf(project.parts.slice(0, 2), { 'folder:data': 5, 'volume:pg': -1 }), null)
  assert.equal(sizeOf([], undefined), null)
})

test('progress', () => {
  assert.equal(stateText({ state: 'packing', done: 50, total: 100 }), 'Packing 50%')
  assert.equal(stateText({ state: 'packing', done: 120, total: 100 }), 'Packing 99%')
  assert.equal(stateText({ state: 'unpacking', done: 0, total: 0 }), 'Unpacking…')
  const items = [{ state: 'failed' }, { state: 'packing', done: 1, total: 2 }, { state: 'waiting' }, { state: 'waiting' }]
  const p = jobProgress(items)
  assert.deepEqual([p.item, p.number, p.part], [items[1], 2, 0.375])
  assert.equal(jobProgress([{ state: 'done' }]).part, 1)
  assert.equal(jobProgress([{ state: 'done' }, { state: 'waiting' }]).number, 2)
})

test('state and history', () => {
  const failed = { '/docker/a': { name: 'a', error: 'no space' } }
  assert.equal(backupState({ failed: {}, saved: 0 }).title, 'No backups yet')
  const s = { on: true }
  const now = (runs, schedules = [s], saved = 2) => backupState({ failed: {}, saved, schedules, runs })
  assert.equal(now([], []).title, 'No schedule')
  assert.equal(now([], [{ on: false }]).title, 'Schedules paused')
  assert.equal(now([{ kind: 'backup', state: 'done' }]).state, 'none')
  assert.equal(now([{ kind: 'backup', state: 'done' }, { kind: 'schedule', state: 'done' }]).state, 'done')
  assert.equal(now([{ kind: 'schedule', state: 'skipped', reason: 'off' }, { kind: 'schedule', state: 'done' }]).text, 'off')
  assert.deepEqual(backupState({ failed, saved: 2 }), { state: 'failed', title: 'a failed', text: 'no space' })
  assert.equal(backupState({ failed: { ...failed, b: { name: 'b', error: 'x' } }, saved: 2 }).title, '2 projects failed')
  assert.equal(backupState({ folder: { path: '/b', problem: 'Read-only' }, failed, saved: 0 }).text, 'Read-only')
  assert.equal(backupState({ folder: { path: '/b', problem: 'Folder unavailable' }, failed, saved: 0 }).text, '/b')
  assert.equal(runText({ names: ['a', 'b', 'c', 'd'] }), 'a, b +2')
  assert.equal(runText({ names: ['a', 'b'], failed: [{ name: 'b', error: 'x' }] }), 'b: x')
  assert.equal(runText({ names: ['a'], reason: 'off' }), 'a · off')
})

test('day and time', () => {
  const at = (...a) => new Date(...a).getTime()
  const now = at(2026, 0, 2, 9, 0)
  assert.equal(dayTime(at(2026, 0, 2, 0, 5) / 1000, now), 'Today 00:05')
  assert.equal(dayTime(at(2026, 0, 1, 23, 59) / 1000, now), 'Yesterday 23:59')
  assert.equal(dayTime(at(2026, 0, 3, 4, 0) / 1000, now), 'Tomorrow 04:00')
  assert.equal(dayTime(at(2025, 11, 20, 3, 0) / 1000, now), 'Dec 20 2025 03:00')
  assert.equal(dayTime(at(2026, 0, 2) / 1000, at(2026, 5, 1)), 'Jan 2 00:00')
})

test('import list', () => {
  const b = (path) => ({ path })
  const list = [b('/b/web/web_2.tar.gz'), b('/b/loose.tar.gz'), b('/b/web/web_1.tar.gz'), b('/b/db/db_1.tar.gz')]
  assert.deepEqual(importRows(list, '/b', '', '').map((r) => r.name), ['db', 'web', 'loose.tar.gz'])
  assert.deepEqual(importRows(list, '/b/', 'web', 'zzz').map((r) => r.name), ['web_2.tar.gz', 'web_1.tar.gz'])
  assert.deepEqual(importRows(list, '/b', '', 'W').map((r) => r.name), ['web'])
})

test('schedules', () => {
  assert.equal(scheduleTitle(newSchedule()), 'Every day 04:00')
  assert.equal(scheduleTitle({ days: [0], time: '03:30' }), 'Sun 03:30')
  assert.equal(scheduleTitle({ days: [0, 1, 3, 5], time: '03:30' }), 'Mon, Wed, Fri, Sun 03:30')
  assert.deepEqual([[1, 2, 3, 4, 5], [0, 6], [0, 5]].map(daysName), ['Weekdays', 'Weekends', ''])
  assert.deepEqual(toggleDay([1, 5], 3), [1, 3, 5])
  assert.deepEqual(toggleDay([1, 5], 5), [1])
  assert.deepEqual(toggleDay([1], 1), [1])
  const s = { on: true, keep: 7, projects: ['a', 'b', 'c', 'd'].map((name) => ({ name })) }
  assert.equal(scheduleText(s), 'a, b +2 · Keep 7')
  assert.equal(scheduleText({ ...s, on: false }), 'a, b +2 · Paused')
  assert.equal(nextRun([{ on: false, next: 1 }, { on: true, next: 9 }, { on: true, next: 5 }]), 5)
  assert.equal(nextRun([]), 0)
  const pick = togglePart(project, toggleProject(project, newPick()), project.parts[2])
  assert.deepEqual(schedulePick(scheduleProject(project, pick)), pick)
  const gone = { ...pick, extra: [...pick.extra, 'mount:/gone'] }
  assert.deepEqual(scheduleProject(project, gone).extra, pick.extra)
  assert.deepEqual(scheduleProject({ ...project, parts: [], deleted: true }, gone).extra, gone.extra)
  assert.deepEqual(schedulePick({ data: true, skip: null }), { on: true, data: true, skip: [], extra: [] })
})
