import test from 'node:test'
import assert from 'node:assert/strict'
import { oneAtATime } from './refresh.js'

const tick = () => new Promise((r) => setTimeout(r, 5))

test('a call during a run waits for data read after it', async () => {
  let server = 'old'
  let seen = ''
  const runs = []
  const load = oneAtATime(async (silent) => {
    runs.push(silent)
    const read = server
    await tick()
    seen = read
  })
  load()
  server = 'new'
  await Promise.all([load(), load()])
  assert.equal(seen, 'new')
  assert.deepEqual(runs, [false, true]) // two calls share one more run
  await load()
  assert.equal(runs.length, 3)
})

test('a failed run does not block the next one', async () => {
  let n = 0
  const load = oneAtATime(async () => {
    if (++n === 1) throw new Error('x')
  })
  const first = assert.rejects(load())
  await load()
  await first
  assert.equal(n, 2)
})
