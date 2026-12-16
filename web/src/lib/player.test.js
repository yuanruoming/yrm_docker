import assert from 'node:assert/strict'
import { test } from 'node:test'
import { clock } from './player.js'

test('clock', () => {
  assert.equal(clock(NaN), '0:00')
  assert.equal(clock(65.9), '1:05')
  assert.equal(clock(3665), '1:01:05')
})
