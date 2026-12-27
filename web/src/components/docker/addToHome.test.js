// New Compose → Save & Start → Add to Home, with the real modules and a pretend server.
import test, { after, before, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'

const DIR = '/docker/app'
const PROJECT = { name: 'app', dir: DIR, file: 'docker-compose.yaml', total: 1 }
const container = (fields) => ({ id: 'c1', name: 'app', composeProject: 'app', composeService: 'app', image: 'x', ports: [], ...fields })
const { setTimeout: keepAlive } = globalThis
const tick = (ms = 5) => new Promise((r) => keepAlive(r, ms))

let vite, docker, toasts
let state // what the server knows
let onStart // the compose command finishes

function answer(path, body) {
  switch (path) {
    case '/api/docker/overview': return { overview: { available: true } }
    case '/api/docker/compose/projects': return { projects: state.projects }
    case '/api/docker/containers': return { containers: state.containers }
    case '/api/bootstrap': return { apps: state.apps }
    case '/api/apps': {
      const app = { id: state.apps.length + 1, ...body }
      state.apps.push(app)
      return app
    }
    default: return {}
  }
}

before(async () => {
  // Timers of the app (toasts, Vite's own) must not keep the test process alive.
  for (const name of ['setInterval', 'setTimeout']) {
    const real = globalThis[name]
    globalThis[name] = (...args) => real(...args).unref()
  }
  const target = () => new EventTarget()
  globalThis.window = Object.assign(target(), {
    matchMedia: () => Object.assign(target(), { matches: false }),
    location: { hostname: '192.168.0.5', href: 'http://192.168.0.5:10443/' },
    innerWidth: 1200,
    innerHeight: 800,
  })
  globalThis.document = Object.assign(target(), {
    documentElement: { classList: { toggle() {} } },
    querySelector: () => ({}),
    createElement: () => ({}), // Vue asks for one while it loads
    visibilityState: 'visible',
  })
  globalThis.fetch = async (path, opts = {}) => {
    if (path === '/api/docker/compose/save') {
      onStart()
      return new Response('Started\n[done]\n')
    }
    const text = JSON.stringify(answer(path, opts.body && JSON.parse(opts.body)))
    await tick() // the answer was made before it arrives
    return new Response(text)
  }
  vite = await createServer({ logLevel: 'error', server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true }, appType: 'custom' })
  docker = await vite.ssrLoadModule('/src/components/docker/useDocker.js')
  toasts = (await vite.ssrLoadModule('/src/lib/toast.js')).toastState
})
after(() => vite.close())
beforeEach(() => {
  state = { projects: [], containers: [], apps: [] }
  toasts.items.splice(0)
})

const save = (home) => docker.handleComposeSaved({
  dir: DIR, filename: 'docker-compose.yaml', content: '', mode: 'up', env: '',
  home: { name: '', url: '', builtInWindow: true, pinned: true, ...home },
})
const starts = (fields) => () => {
  state.projects = [PROJECT]
  state.containers = [container(fields)]
}
const messages = () => toasts.items.map((t) => t.message).join(' | ')

async function untilAsked() {
  for (let i = 0; i < 200 && !docker.servicePick.open; i++) await tick()
  assert.equal(docker.servicePick.open, true)
}

test('a published port: added with both options', async () => {
  onStart = starts({ ports: ['8080→80/tcp'] })
  await save()
  const [app] = state.apps
  assert.equal(app.url, 'http://192.168.0.5:8080')
  assert.equal(app.builtInWindow, true)
  assert.equal(app.pinned, true)
})

test('a refresh that began before the start does not hide the port', async () => {
  state.projects = [PROJECT]
  state.containers = [container()]
  onStart = () => {
    docker.loadData(true)
    // The refresh above reads the containers a moment later: change them after that.
    setTimeout(starts({ ports: ['8080→80/tcp'] }), 8)
  }
  const stream = globalThis.fetch
  globalThis.fetch = async (path, opts) => {
    const res = await stream(path, opts)
    if (path === '/api/docker/compose/save') await tick(9)
    return res
  }
  try {
    await save()
  } finally {
    globalThis.fetch = stream
  }
  assert.equal(state.apps[0]?.url, 'http://192.168.0.5:8080')
})

test('host networking with one possible port', async () => {
  onStart = starts({ hostPorts: [8384] })
  await save()
  assert.equal(state.apps[0].url, 'http://192.168.0.5:8384')
})

test('host networking with several ports asks', async () => {
  onStart = starts({ hostPorts: [8384, 22000] })
  const done = save()
  await untilAsked()
  assert.equal(docker.servicePick.kind, 'port')
  assert.deepEqual(docker.servicePick.options.map((o) => o.name), ['8384', '22000'])
  docker.closeServicePick('8384')
  await done
  assert.equal(state.apps[0].url, 'http://192.168.0.5:8384')
  assert.equal(state.apps[0].pinned, true)
})

test('host networking with a domain does not ask', async () => {
  onStart = starts({ hostPorts: [8384, 22000] })
  await save({ url: 'https://sync.example.com' })
  assert.equal(state.apps[0].url, 'https://sync.example.com')
})

test('says why nothing was added', async () => {
  onStart = starts({ ports: ['5432→5432/tcp'] })
  await save()
  assert.equal(state.apps.length, 0)
  assert.match(messages(), /Not added to Home: no web port found/)
})
