import { test } from 'node:test'
import assert from 'node:assert/strict'
import { issueText, summarize } from './health.js'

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
