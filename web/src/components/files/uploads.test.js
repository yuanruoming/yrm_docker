// The upload queue with the real modules, a pretend server and pretend files.
import test, { after, afterEach, before, beforeEach } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'

const { setTimeout: keepAlive } = globalThis
const tick = (ms = 5) => new Promise((r) => keepAlive(r, ms))
const PAGE = '<h1>Welcome</h1>' // of a proxy, with status 200

let vite, up
let parts, done // what the server has: id → bytes, finished names
let intercept // (step, name) → 'cut' | 'page' | 'token' | undefined

async function until(what, check) {
  for (const end = Date.now() + 5000; !check(); await tick()) {
    if (Date.now() > end) assert.fail(`not in time: ${what}`)
  }
}

// A file that is gone keeps its name and size, only reading it fails.
const file = (name, { size = 100, gone = false } = {}) => ({
  name, size, lastModified: 1,
  slice: (from, to) => ({
    size: Math.min(to, size) - from,
    arrayBuffer: async () => {
      if (gone) throw new DOMException('gone', 'NotReadableError')
      return new ArrayBuffer(Math.min(to, size) - from)
    },
  }),
})

function answer(path, body) {
  if (path.startsWith('/api/files/list')) return { items: [] }
  const step = path.split('/').pop()
  const how = intercept(step, body?.name)
  if (how === 'cut') throw new TypeError('Failed to fetch')
  if (how === 'page') return null
  if (step === 'start') return { id: body.name, offset: parts[body.name] ??= 0 }
  if (step === 'finish') {
    assert.equal(parts[body.name], body.size)
    done.push(body.name)
    return { name: body.name }
  }
  return { ok: true }
}

class Xhr {
  upload = {}
  open(method, url) {
    this.name = /upload\/([^?]+)/.exec(url)[1]
    this.offset = Number(/offset=(\d+)/.exec(url)[1])
  }
  setRequestHeader() {}
  abort() { this.end('onabort') }
  end(event) {
    if (this.ended) return
    this.ended = true
    this[event]?.()
    this.onloadend?.()
  }
  async send(body) {
    await tick()
    const how = intercept('chunk', this.name)
    const read = await body.arrayBuffer().catch(() => null)
    if (!read || how === 'cut') return this.end('onerror')
    this.status = 200
    if (how === 'page') this.responseText = PAGE
    else if (how === 'token') Object.assign(this, { status: 403, responseText: '{"error":"invalid csrf token"}' })
    else {
      assert.equal(this.offset, parts[this.name])
      parts[this.name] += read.byteLength
      this.responseText = JSON.stringify({ offset: parts[this.name] })
    }
    this.end('onload')
  }
}

before(async () => {
  // Timers of the app must not keep the test process alive.
  for (const name of ['setInterval', 'setTimeout']) {
    const real = globalThis[name]
    globalThis[name] = (...args) => real(...args).unref()
  }
  const target = () => new EventTarget()
  globalThis.window = Object.assign(target(), { matchMedia: () => Object.assign(target(), { matches: false }) })
  globalThis.document = Object.assign(target(), {
    documentElement: { classList: { toggle() {} } },
    querySelector: () => ({}),
    createElement: () => ({}),
    visibilityState: 'visible',
  })
  globalThis.XMLHttpRequest = Xhr
  globalThis.fetch = async (path, opts = {}) => {
    await tick()
    const data = answer(path, opts.body && JSON.parse(opts.body))
    return new Response(data ? JSON.stringify(data) : PAGE)
  }
  vite = await createServer({ logLevel: 'error', server: { middlewareMode: true, ws: false, watch: null }, optimizeDeps: { noDiscovery: true }, appType: 'custom' })
  up = await vite.ssrLoadModule('/src/components/files/uploads.js')
})
after(() => vite.close())
beforeEach(() => {
  parts = {}
  done = []
  intercept = () => {}
})
afterEach(() => up.cancelAllUploads())

const upload = (name) => up.uploads.find((u) => u.name === name)
const reconnect = () => window.dispatchEvent(new Event('online')) // no waiting for the next try
const once = (step, how) => {
  let used = false
  intercept = (s) => {
    if (s !== step || used) return
    used = true
    return how
  }
}

test('a file that was deleted before its turn does not hold up the others', async () => {
  await up.addUploads('/data', [file('a', { gone: true }), file('b')])
  await until('b is uploaded', () => done.includes('b'))
  assert.equal(upload('a').state, 'error')
  assert.equal(upload('a').error, 'The file was changed or deleted')
  assert.deepEqual(done, ['b'])
})

test('a lost connection is waited for', async () => {
  for (const step of ['start', 'chunk', 'finish']) {
    once(step, 'cut')
    await up.addUploads('/data', [file(step)])
    await until('waiting', () => upload(step)?.state === 'waiting')
    reconnect()
    await until('uploaded', () => done.includes(step))
    assert.equal(up.uploads.length, 0)
  }
})

test('the page of a proxy is not taken for an answer', async () => {
  for (const step of ['start', 'chunk', 'finish']) {
    once(step, 'page')
    await up.addUploads('/data', [file(step)])
    await until('waiting', () => upload(step)?.state === 'waiting')
    reconnect()
    await until('uploaded', () => done.includes(step))
  }
})

test('goes on after signing in again in another tab', async () => {
  once('chunk', 'token')
  await up.addUploads('/data', [file('a')])
  await until('uploaded', () => done.includes('a') || upload('a')?.state === 'error')
  assert.deepEqual(done, ['a'])
})
