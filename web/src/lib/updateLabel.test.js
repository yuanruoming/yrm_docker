import test from 'node:test'
import assert from 'node:assert/strict'
import { updateLabel } from './updateLabel.js'

test('updateLabel', () => {
  assert.equal(updateLabel(null, 'v1.1.0'), 'Not checked')
  assert.equal(updateLabel({ available: false }, 'v1.1.0'), 'Up to date')
  assert.equal(updateLabel({ available: true, version: 'v1.2.0' }, 'v1.1.0'), 'v1.2.0 available')
  assert.equal(updateLabel({ available: true, version: 'v1.1.0' }, 'v1.1.0'), 'New build available')
  assert.equal(updateLabel({ available: true }, 'v1.1.0'), 'New build available')
})
