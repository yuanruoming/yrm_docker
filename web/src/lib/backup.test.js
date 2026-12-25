import { test } from 'node:test'
import assert from 'node:assert/strict'
import { chosenParts, contentsOf, lastText, newPick, sizeOf, stateText, toggleData, togglePart } from './backup.js'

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

test('data starts off and takes only the project itself', () => {
  assert.deepEqual(ids(newPick()), [])
  assert.deepEqual(ids(toggleData(project, newPick())), ['folder:data', 'volume:pg'])
})

test('single parts', () => {
  let pick = togglePart(project, newPick(), project.parts[1])
  assert.deepEqual(ids(pick), ['volume:pg'])
  pick = togglePart(project, pick, project.parts[2])
  assert.deepEqual(ids(pick), ['volume:pg', 'mount:/data/media'])
  pick = togglePart(project, togglePart(project, pick, project.parts[1]), project.parts[2])
  assert.equal(pick.data, false)
  assert.deepEqual(ids(toggleData(project, pick)), ['folder:data', 'volume:pg'])
})

test('a new folder is included, a new outside place is not', () => {
  const pick = togglePart(project, toggleData(project, newPick()), project.parts[0])
  const later = { ...project, parts: [...project.parts, { id: 'folder:new' }, { id: 'mount:/data/b', optional: true }] }
  assert.deepEqual(chosenParts(later, pick).map((p) => p.id), ['volume:pg', 'folder:new'])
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

test('last backup and texts', () => {
  const list = [{ dir: '/docker/a', created: 9, parts: [], config: true }, { dir: '/docker/b', created: 8, parts: ['x'] }, { dir: '/docker/a', created: 5, parts: ['data'], config: true }]
  const ago = (t) => `t${t}`
  assert.equal(lastText([list[0], list[2]], ago), 't5 · 2 backups')
  assert.equal(lastText([list[0]], ago), 'YAML only, t9 · 1 backup')
  assert.equal(lastText([], ago), '')
  assert.equal(stateText({ state: 'unpacking', done: 1, total: 4 }), 'Unpacking 25%')
  assert.equal(contentsOf(list[2]), 'YAML + .env · data')
  assert.equal(stateText({ state: 'packing', done: 50, total: 100 }), 'Packing 50%')
  assert.equal(stateText({ state: 'packing', done: 120, total: 100 }), 'Packing 99%')
  assert.equal(stateText({ state: 'packing', done: 0, total: 0 }), 'Packing…')
})
