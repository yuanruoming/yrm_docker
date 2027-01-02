// Services taken out of the YAML, with the real modules and a pretend server.
import test, { after, before, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'

const P = { name: 'app', dir: '/docker/app', file: 'compose.yaml', total: 2, running: 2, status: 'running' }
const { setTimeout: keepAlive } = globalThis
const tick = (ms = 5) => new Promise((r) => keepAlive(r, ms))
const container = (service, fields) => ({ id: service, name: `app-${service}`, composeProject: 'app', composeService: service, composeConfigHash: 'h', state: 'running', status: 'Up', image: 'x', ports: [], ...fields })

let vite, docker, toasts
let state, calls

before(async () => {
  for (const name of ['setInterval', 'setTimeout']) { // must not keep the test process alive
    const real = globalThis[name]
    globalThis[name] = (...args) => real(...args).unref()
  }
  const target = () => new EventTarget()
  globalThis.window = Object.assign(target(), {
    matchMedia: () => Object.assign(target(), { matches: false }),
    location: { hostname: 'x', href: 'http://x/' }, innerWidth: 1200, innerHeight: 800,
  })
  globalThis.document = Object.assign(target(), {
    documentElement: { classList: { toggle() {} } }, querySelector: () => ({}), createElement: () => ({}), visibilityState: 'visible',
  })
  globalThis.fetch = async (path, opts = {}) => {
    await tick()
    if (opts.method === 'POST') calls.push(path)
    if (/compose\/(action|delete)$/.test(path)) return new Response(state.output)
    const answers = {
      '/api/docker/overview': { overview: { available: true } },
      '/api/docker/compose/projects': { projects: [P] },
      '/api/docker/containers': { containers: state.containers },
      '/api/docker/compose/hashes': state.hashes,
    }
    return new Response(JSON.stringify(answers[path.split('?')[0]] || {}))
  }
  vite = await createServer({ logLevel: 'error', server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true }, appType: 'custom' })
  docker = await vite.ssrLoadModule('/src/components/docker/useDocker.js')
  toasts = (await vite.ssrLoadModule('/src/lib/toast.js')).toastState
})
after(() => vite.close())
beforeEach(async () => {
  calls = []
  state = {
    containers: [container('db'), container('admin')],
    hashes: { hashes: { db: 'h' }, orphans: [{ id: 'admin', kept: false }] },
    output: '',
  }
  toasts.items.splice(0)
  await docker.loadData()
})

const [db, admin] = [container('db'), container('admin')]
const messages = () => toasts.items.map((t) => t.message).join(' | ')

test('it is a change that Build applies', async () => {
  await docker.checkPending(P)
  assert.equal(docker.pendingOf(P).length, 1)
  assert.equal(docker.isOrphan(P, admin), true)
  assert.equal(docker.isOrphan(P, db), false)
  state.hashes = { hashes: { db: 'h' }, orphans: [] }
  await docker.checkPending(P)
  assert.equal(docker.pendingOf(P).length, 0)
  assert.equal(docker.isOrphan(P, admin), false)
})

test('a container that Build keeps is not a change', async () => {
  state.hashes.orphans[0].kept = true
  await docker.checkPending(P)
  assert.equal(docker.pendingOf(P).length, 0)
  assert.equal(docker.isOrphan(P, admin), true)
})

test('compose does not know the service: its container is stopped directly', async () => {
  state.output = '\n[done]\n'
  await docker.checkPending(P)
  await docker.runServiceAction(P, admin, 'stop')
  assert.deepEqual(calls, ['/api/docker/containers/admin/stop'])
  calls = []
  await docker.runServiceAction(P, db, 'stop')
  assert.deepEqual(calls, ['/api/docker/compose/action'])
})

test('the result says what was removed', async () => {
  const run = async (action, output) => {
    toasts.items.splice(0)
    state.output = output + '\n[done]\n'
    await docker.runComposeAction(P, action)
    return messages()
  }
  const removed = (name) => `Removed ${name}: not in the YAML\n`
  assert.match(await run('build', removed('app-admin')), /^app built and started, 1 removed$/)
  assert.match(await run('up', removed('app-a') + removed('app-b')), /^app started, 2 removed$/)
  assert.match(await run('update', removed('app-admin') + '\n[result] up-to-date'), /^app is up to date, 1 removed$/)
  assert.match(await run('up', ' Container app-db Removed\n'), /^app started$/)
})

test('Delete says which volumes stay, not which containers went', async () => {
  const run = async (output) => {
    toasts.items.splice(0)
    state.output = `Removed app-admin: not in the YAML\n${output}\n[done]\n`
    docker.deleteDialog.project = P
    await docker.deleteProject()
    return messages()
  }
  assert.equal(await run('Removed volume app_a\n'), 'app deleted')
  assert.equal(await run('Kept volume app_a: in use\n'), 'app deleted, 1 volume kept')
})
