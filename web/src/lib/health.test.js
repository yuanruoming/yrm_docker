import { test } from 'node:test'
import assert from 'node:assert/strict'
import { homeRows, homeStatus, issueText, sortForHome, summarize } from './health.js'

const up = { name: 'up', state: 'running', status: 'Up 2 hours' }
const stopped = { name: 'whoami', state: 'exited', status: 'Exited (2) 5 minutes ago', manualStop: true }
const finished = { name: 'job', state: 'exited', status: 'Exited (0) 5 minutes ago' }
const crashed = { name: 'crasher', state: 'exited', status: 'Exited (1) 5 minutes ago' }
const created = { name: 'web', state: 'created', status: 'Created' }
const unhealthy = { name: 'db', state: 'running', status: 'Up 1 hour (unhealthy)' }

test('stopped on purpose or finished normally is healthy', () => {
  const h = summarize([up, stopped, finished])
  assert.equal(h.level, 'ok')
  assert.deepEqual(h.issues, [])
  assert.equal(h.running, 1)
  assert.equal(h.detail, 'No containers have problems.')
  assert.equal(summarize([up]).detail, 'All containers are running.')
})

test('crashed, unhealthy and never started are listed', () => {
  const h = summarize([created, stopped, crashed, unhealthy])
  assert.equal(h.level, 'bad')
  assert.deepEqual(h.issues.map((c) => c.name), ['crasher', 'db', 'web'])
  assert.deepEqual(h.issues.map(issueText), ['Crashed (exit code 1)', 'Unhealthy', 'Created, never started'])
  assert.equal(summarize([up, created]).level, 'warn')
})

test('phone home: what matters comes first', () => {
  const p = (name, running, total) => ({ name, running, total })
  const all = [p('b', 1, 1), p('a', 2, 2), p('web', 0, 2), p('new', 0, 0), p('part', 1, 2), p('sick', 1, 1)]
  const of = (x) => (x.name === 'sick' ? [unhealthy] : [up])
  const sorted = sortForHome(all, of)
  assert.deepEqual(sorted.map((x) => x.name), ['sick', 'new', 'part', 'web', 'a', 'b'])
  assert.equal(homeRows(sorted), 5)
  assert.equal(homeRows(sorted, 2), 3)
})

test('phone home: the status line', () => {
  const on = { name: 'a', running: 1, total: 1 }
  const off = { name: 'b', running: 0, total: 1 }
  assert.deepEqual(homeStatus([on], [up]), { level: 'ok', text: 'Everything is running' })
  assert.deepEqual(homeStatus([on, off], [up, stopped]), { level: 'warn', text: '1 project not running' })
  assert.deepEqual(homeStatus([on, off], [crashed, unhealthy]), { level: 'bad', text: '2 containers need attention' })
  assert.equal(homeStatus([], []).text, 'No projects yet')
})
