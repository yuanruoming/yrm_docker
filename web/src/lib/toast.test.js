import assert from 'node:assert/strict'
import { test } from 'node:test'
import { splitName, toast, toastState } from './toast.js'

const shown = () => toastState.items.map((t) => [t.id, t.kind, t.message])

test('a result replaces its progress toast in place', () => {
  const a = toast.progress('Stopping a…', { onClick: () => {} })
  const b = toast.progress('Stopping b…')
  assert.equal(toast.success('a stopped', { replace: a }), a)
  assert.deepEqual(shown(), [[a, 'success', 'a stopped'], [b, 'progress', 'Stopping b…']])
  assert.equal(toastState.items[0].onClick, null)
  toast.dismiss(a)
  const c = toast.error('a failed', { replace: a }) // already gone: a new toast
  assert.notEqual(c, a)
  assert.deepEqual(shown(), [[b, 'progress', 'Stopping b…'], [c, 'error', 'a failed']])
  toast.dismiss(b)
  toast.dismiss(c)
})

test('splitName finds the part that may be shortened', () => {
  assert.deepEqual(splitName('Stopping web…', 'web'), ['Stopping ', 'web…', ''])
  assert.deepEqual(splitName('web stopped', 'web'), ['', 'web', ' stopped'])
  assert.deepEqual(splitName('Saved', ''), ['Saved'])
})
