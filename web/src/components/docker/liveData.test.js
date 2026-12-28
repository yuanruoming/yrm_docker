// The live connections of the Docker window, with the real modules and pretend connections.
import test, { after, before, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import * as vue from 'vue'
import { createServer } from 'vite'

const { setTimeout: keepAlive } = globalThis
const tick = (ms = 5) => new Promise((r) => keepAlive(r, ms))
const EVENTS = '/api/docker/events'
const STATS = '/api/docker/stats/stream'

let vite, docker, stats
let sources, lists, signedIn

async function until(what, check) {
  for (const end = Date.now() + 3000; !check(); await tick()) {
    if (Date.now() > end) assert.fail(`not in time: ${what}`)
  }
}

class Source extends EventTarget {
  static CLOSED = 2
  readyState = 0
  constructor(url) {
    super()
    this.url = url
    sources.push(this)
  }
  open() { this.readyState = 1; this.onopen?.() }
  // final: the answer was not a stream, like the 502 of a proxy. The browser gives up.
  fail(final) { this.readyState = final ? 2 : 0; this.onerror?.() }
  close() { this.readyState = 2 }
}

before(async () => {
  // Timers must not keep the test process alive, and nobody waits 3 seconds to connect again.
  for (const name of ['setInterval', 'setTimeout']) {
    const real = globalThis[name]
    globalThis[name] = (fn, ms, ...args) => real(fn, ms === 3000 ? 30 : ms, ...args).unref()
  }
  const target = () => new EventTarget()
  globalThis.window = Object.assign(target(), {
    matchMedia: () => Object.assign(target(), { matches: false }),
    location: { hostname: 'x', href: 'http://x/' }, innerWidth: 1200, innerHeight: 800,
  })
  globalThis.document = Object.assign(target(), {
    documentElement: { classList: { toggle() {} } }, querySelector: () => ({}), createElement: () => ({}), visibilityState: 'visible',
  })
  globalThis.EventSource = Source
  globalThis.fetch = async (path) => {
    if (path === '/api/docker/overview') lists++
    return signedIn ? new Response('{}') : new Response('{"error":"authentication required"}', { status: 401 })
  }
  vite = await createServer({ logLevel: 'error', server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true }, appType: 'custom' })
  docker = await vite.ssrLoadModule('/src/components/docker/useDocker.js')
  stats = await vite.ssrLoadModule('/src/components/docker/liveStats.js')
})
after(() => vite.close())
beforeEach(() => { sources = []; lists = 0; signedIn = true })

const of = (url) => sources.filter((s) => s.url === url)

// Opens the window, runs the test and closes it.
async function withWindow(use, url, run) {
  const open = vue.ref(true)
  const scope = vue.effectScope()
  scope.run(() => use(() => open.value))
  try {
    await until('the connection', () => of(url).length === 1)
    await run(open)
  } finally {
    open.value = false
    await tick(60)
    scope.stop()
  }
}

test('the list is loaded again after a lost connection, not at the first one', () => withWindow(docker.useDockerData, EVENTS, async () => {
  const [s] = of(EVENTS)
  s.open()
  await tick(30)
  assert.equal(lists, 1) // of opening the window
  s.fail()
  s.open()
  await until('loaded again', () => lists === 2)
  assert.equal(of(EVENTS).length, 1) // the browser did it, no second connection
}))

test('connects again after the browser gave up', () => withWindow(docker.useDockerData, EVENTS, async () => {
  of(EVENTS)[0].open()
  of(EVENTS)[0].fail(true)
  await until('a new connection', () => of(EVENTS).length === 2)
  of(EVENTS)[1].fail(true) // still away
  await until('another one', () => of(EVENTS).length === 3)
  const before = lists
  of(EVENTS)[2].open()
  await until('loaded again', () => lists === before + 1)
  of(EVENTS)[2].dispatchEvent(new Event('change'))
  await until('changes arrive', () => lists === before + 2)
}))

test('a closed window does not connect again', async () => {
  await withWindow(docker.useDockerData, EVENTS, async (open) => {
    of(EVENTS)[0].fail(true)
    open.value = false
    await tick(100)
    assert.equal(of(EVENTS).length, 1)
  })
})

test('the live usage comes back as well', () => withWindow(stats.useLiveStats, STATS, async () => {
  of(STATS)[0].open()
  of(STATS)[0].fail(true)
  await until('a new connection', () => of(STATS).length === 2)
  of(STATS)[1].dispatchEvent(new MessageEvent('host', { data: '{"cpu":12,"memUsed":1,"memTotal":2}' }))
  assert.equal(stats.hostNow.value.cpu, 12)
}))
