import { test } from 'node:test'
import assert from 'node:assert/strict'
import { archiveName, breadcrumbs, deleteMessage, favoriteLabels, fileIcon, fileSize, isArchive, isPhoto, jobDone, jobLabel, parentPath, placeOf, rootLabel, rootOf, sortItems, usedByMessage, viewKind } from './files.js'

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

test('favorites and search results', () => {
  assert.deepEqual(favoriteLabels(['/data/a/photos', '/data/b/photos', '/data/x']).map((f) => f.label), ['photos (a)', 'photos (b)', 'x'])
  assert.equal(placeOf('/data/a/b', '/data/a'), 'b')
  assert.equal(placeOf('/data/a', '/data/a'), '')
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

test('archives', () => {
  for (const n of ['a.zip', 'A.7Z', 'a.tar.gz', 'a.tgz', 'a.7z.001', 'a.part1.rar', 'a.part01.rar', 'a.rar']) assert.ok(isArchive(n), n)
  for (const n of ['.zip', 'a.gz', 'a.part2.rar', 'a.7z.002', 'zip', 'a.zip.txt']) assert.ok(!isArchive(n), n)
  assert.equal(archiveName([{ name: 'a.b.txt' }], 'data'), 'a.b.zip')
  assert.equal(archiveName([{ name: 'v1.2', dir: true }], 'data'), 'v1.2.zip')
  assert.equal(archiveName([{ name: '.env' }], 'data'), '.env.zip')
  assert.equal(archiveName([{}, {}], 'data'), 'data.zip')
})

test('job texts', () => {
  assert.equal(jobLabel({ kind: 'copy', name: 'a', count: 1 }), 'Copying a')
  assert.equal(jobDone({ kind: 'move', name: 'a', count: 3, skipped: 1 }), 'Moved 3 items (1 special file skipped)')
})

test('delete message names running containers', () => {
  const s = { dir: true, files: 1234, folders: 1, bytes: 2048, complete: true }
  assert.equal(deleteMessage(s), '1,234 files, 1 folder · 2.00 KB\nThis cannot be undone.')
  assert.equal(usedByMessage(['sqlserver']), 'sqlserver is using this. Stop it first.')
  assert.equal(usedByMessage(['a', 'b']), 'a, b are using this. Stop them first.')
  assert.match(deleteMessage({ ...s, complete: false }), /^More than /)
})

test('isPhoto', () => {
  assert.ok(isPhoto({ name: 'IMG_1.JPG' }))
  assert.ok(!isPhoto({ name: 'a.svg' }))
  assert.ok(!isPhoto({ name: 'a.heic' }))
  assert.ok(!isPhoto({ name: 'album.jpg', dir: true }))
})

test('viewKind', () => {
  const kind = (name, more) => viewKind({ name, ...more })
  assert.deepEqual(['a.png', 'a.MKV', 'a.flac', 'a.PDF', 'a.zip', 'pdf'].map((n) => kind(n)), ['photo', 'video', 'audio', 'pdf', '', ''])
  assert.equal(kind('a.pdf', { dir: true }), '')
  assert.equal(kind('a.mp4', { broken: true }), '')
})
