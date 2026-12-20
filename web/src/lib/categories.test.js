import test from 'node:test'
import assert from 'node:assert/strict'
import { groupApps } from './categories.js'

const cats = [{ id: 1, name: 'Monitoring' }, { id: 2, name: 'media' }, { id: 3, name: 'Backup' }]
const app = (name, categoryId = null) => ({ name, categoryId })
const shape = (groups) => groups.map((g) => [g.name, g.apps.map((a) => a.name)])

test('groups and apps are sorted by name, Other comes last', () => {
  const apps = [app('Portainer'), app('sonarr', 2), app('Kuma', 1), app('Jellyfin', 2), app('Old', 99)]
  assert.deepEqual(shape(groupApps(apps, cats)), [
    ['media', ['Jellyfin', 'sonarr']], ['Monitoring', ['Kuma']], ['Other', ['Old', 'Portainer']],
  ])
})

test('unused categories only show when asked for', () => {
  const apps = [app('B'), app('A')]
  assert.deepEqual(shape(groupApps(apps, cats)), [['', ['B', 'A']]])
  assert.deepEqual(shape(groupApps(apps, cats, { empty: true })), [['Backup', []], ['media', []], ['Monitoring', []], ['Other', ['A', 'B']]])
})

test('no categories: the order stays', () => {
  assert.deepEqual(shape(groupApps([app('B'), app('A')], [])), [['', ['B', 'A']]])
  assert.deepEqual(groupApps([], []), [])
})
