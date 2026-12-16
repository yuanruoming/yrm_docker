import assert from 'node:assert/strict'
import { test } from 'node:test'
import { autoScale, clampScale } from './pdf.js'

test('autoScale opens pages at a readable size', () => {
  const a4 = 794
  assert.equal(autoScale(1180, a4), 1)
  assert.equal(autoScale(1920, a4), 1.25)
  assert.equal(autoScale(640, a4), 600 / a4) // never wider than the window
  assert.equal(autoScale(1180, 1280), 1140 / 1280) // slides
  assert.equal(autoScale(0, a4), 1)
})

test('clampScale keeps zoom in range', () => {
  assert.equal(clampScale(0.01), 0.25)
  assert.equal(clampScale(99), 5)
})
