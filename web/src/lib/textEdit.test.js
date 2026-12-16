import { test } from 'node:test'
import assert from 'node:assert/strict'
import { countLines, indent, indentUnit, isText, wrapsByDefault } from './textEdit.js'

test('which files open as text', () => {
  for (const n of ['a.txt', 'A.LOG', 'nginx.conf', 'app.log.1', '.env', '.env.local', 'Dockerfile', 'README', '.gitignore', 'x.srt']) assert.ok(isText(n), n)
  for (const n of ['a.bin', 'log', 'a.exe', 'data', 'a.docx', 'a.log.gz']) assert.ok(!isText(n), n)
  assert.ok(wrapsByDefault('notes.TXT') && wrapsByDefault('README') && !wrapsByDefault('nginx.conf'))
})

test('lines', () => {
  assert.equal(countLines(''), 1)
  assert.equal(countLines('a\nb\n'), 3)
})

const apply = (v, s, e, back, unit = '  ') => {
  const r = indent(v, s, e, unit, back)
  return r && [v.slice(0, r.from) + r.text + v.slice(r.to), r.start, r.end]
}

test('Tab', () => {
  assert.equal(indentUnit('all:\n\techo'), '\t')
  assert.equal(indentUnit('a:\n  b'), '  ')
  assert.deepEqual(apply('ab', 1, 1), ['a  b', 3, 3])
  assert.deepEqual(apply('a\nb\nc', 0, 3), ['  a\n  b\nc', 2, 7])
  assert.deepEqual(apply('a\nb\nc', 0, 2), ['  a\nb\nc', 2, 4]) // the second line is only touched
})

test('Shift+Tab', () => {
  assert.deepEqual(apply('  a\n b', 2, 6, true), ['a\nb', 0, 3])
  assert.deepEqual(apply('\ta', 2, 2, true, '\t'), ['a', 1, 1])
  assert.equal(apply('a', 1, 1, true), null)
})
