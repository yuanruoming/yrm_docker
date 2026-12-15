import { test } from 'node:test'
import assert from 'node:assert/strict'
import { breadcrumbs, deleteMessage, fileIcon, fileSize, parentPath, rootLabel, rootOf, sortItems } from './files.js'

test('sizes', () => {
  assert.equal(fileSize(0), '0 B')
  assert.equal(fileSize(1536), '1.50 KB')
  assert.equal(fileSize(5 * 1024 ** 3), '5.00 GB')
  assert.equal(fileSize(250 * 1024 ** 2), '250 MB')
})

test('paths', () => {
  const roots = ['/data', '/data/photos', '/docker']
  assert.equal(rootOf('/data/photos/a', roots), '/data/photos')
  assert.equal(rootOf('/data2', roots), '')
  assert.equal(parentPath('/data/a'), '/data')
  assert.deepEqual(breadcrumbs('/data/a/b', '/data', 'data'), [
    { name: 'data', path: '/data' }, { name: 'a', path: '/data/a' }, { name: 'b', path: '/data/a/b' },
  ])
})

test('location names', () => {
  const roots = ['/data', '/mnt/a/photos', '/mnt/b/photos']
  assert.equal(rootLabel('/data', roots), 'data')
  assert.equal(rootLabel('/mnt/a/photos', roots), '/mnt/a/photos')
})

test('folders first, numbers in order', () => {
  const f = (name, size = 0, dir = false) => ({ name, size, dir, modified: '2026-01-01T00:00:00Z' })
  const items = [f('img10', 1), f('img2', 5), f('z', 0, true)]
  assert.deepEqual(sortItems(items, 'name').map((i) => i.name), ['z', 'img2', 'img10'])
  assert.deepEqual(sortItems(items, 'size', true).map((i) => i.name), ['z', 'img2', 'img10'])
})

test('icons', () => {
  assert.equal(fileIcon({ name: 'A.JPG' }), 'image')
  assert.equal(fileIcon({ name: 'zip' }), 'file')
  assert.equal(fileIcon({ name: 'x.zip', dir: true }), 'folder')
})

test('delete message names running containers', () => {
  const s = { dir: true, files: 1234, folders: 1, bytes: 2048, complete: true }
  assert.equal(deleteMessage(s, []), '1,234 files, 1 folder · 2.00 KB\nThis cannot be undone.')
  assert.match(deleteMessage(s, ['sqlserver']), /sqlserver is running/)
  assert.match(deleteMessage({ ...s, complete: false }, []), /^More than /)
})
