import test from 'node:test'
import assert from 'node:assert/strict'
import { canEmbed, opensInWindow } from './builtInWindow.js'

const HTTP = 'http://192.168.0.5:10443/'
const HTTPS = 'https://panel.example.com/'
const app = (url, builtInWindow = true) => ({ url, builtInWindow })

test('opensInWindow', () => {
  assert.equal(opensInWindow(app('http://192.168.0.5:3001'), HTTP), true)
  assert.equal(opensInWindow(app('https://kuma.example.com'), HTTP), true)
  assert.equal(opensInWindow(app('https://kuma.example.com'), HTTPS), true)
  assert.equal(opensInWindow(app('/path'), HTTPS), true)

  assert.equal(opensInWindow(app('http://192.168.0.5:3001', false), HTTP), false)
  assert.equal(opensInWindow(app('http://192.168.0.5:3001'), HTTP, true), false)
  assert.equal(opensInWindow(app('http://192.168.0.5:3001'), HTTPS), false)
  assert.equal(opensInWindow(app('smb://nas/share'), HTTP), false)
  assert.equal(opensInWindow(app('http://'), HTTP), false)
  assert.equal(opensInWindow(null, HTTP), false)
})

test('canEmbed ignores the setting', () => {
  assert.equal(canEmbed(app('http://192.168.0.5:3001', false), HTTP), true)
  assert.equal(canEmbed(app('http://192.168.0.5:3001', false), HTTPS), false)
  assert.equal(canEmbed(undefined, HTTP), false)
})
