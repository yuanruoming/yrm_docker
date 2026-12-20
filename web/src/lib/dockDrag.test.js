import test from 'node:test'
import assert from 'node:assert/strict'
import { moveItem, slotShift } from './dockDrag.js'

test('the icons make room exactly where the dragged one ends up', () => {
  const list = ['a', 'b', 'c', 'd']
  for (let from = 0; from < 4; from++) {
    for (let to = 0; to < 4; to++) {
      const shown = []
      list.forEach((x, i) => { shown[i === from ? to : i + slotShift(i, from, to)] = x })
      assert.deepEqual(shown, moveItem(list, from, to), `${from} to ${to}`)
    }
  }
  assert.deepEqual(list, ['a', 'b', 'c', 'd'])
})
