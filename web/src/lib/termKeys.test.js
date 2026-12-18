import test from 'node:test'
import assert from 'node:assert/strict'
import { keyData, withCtrl } from './termKeys.js'

test('arrow keys follow the mode of the running program', () => {
  assert.equal(keyData('Up'), '\x1b[A')
  assert.equal(keyData('Up', true), '\x1bOA')
  assert.equal(keyData('Left', true, true), '\x1b[1;5D')
  assert.equal(keyData('Esc'), '\x1b')
  assert.equal(keyData('Tab'), '\t')
})

test('Ctrl changes one typed character and nothing else', () => {
  assert.equal(withCtrl('c'), '\x03')
  assert.equal(withCtrl('D'), '\x04')
  assert.equal(withCtrl('['), '\x1b')
  assert.equal(withCtrl('1'), '1')
  assert.equal(withCtrl('ls -l'), 'ls -l')
  assert.equal(withCtrl('é'), 'é')
})
