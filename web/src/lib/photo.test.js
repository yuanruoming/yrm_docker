import assert from 'node:assert/strict'
import { test } from 'node:test'
import { clampPan, fitSize, zoomAt } from './photo.js'

const area = { w: 1000, h: 500 }

test('fitSize fits large pictures and leaves small ones', () => {
  assert.deepEqual(fitSize({ width: 4000, height: 1000 }, area), { w: 1000, h: 250 })
  assert.deepEqual(fitSize({ width: 100, height: 50 }, area), { w: 100, h: 50 })
  assert.deepEqual(fitSize({ width: 0, height: 0 }, area), { w: 0, h: 0 })
})

test('zoomAt keeps the point under the mouse', () => {
  const v = zoomAt({ scale: 1, x: 0, y: 0 }, 2, { x: 100, y: -50 })
  assert.deepEqual(v, { scale: 2, x: -100, y: 50 })
  assert.deepEqual(zoomAt(v, 1, { x: 100, y: -50 }), { scale: 1, x: 0, y: 0 })
})

test('clampPan stops at the edges', () => {
  const box = { w: 1000, h: 250 }
  assert.deepEqual(clampPan({ scale: 2, x: 900, y: 40 }, box, area), { x: 500, y: 0 })
  assert.deepEqual(clampPan({ scale: 4, x: -100, y: -900 }, box, area), { x: -100, y: -250 })
})
