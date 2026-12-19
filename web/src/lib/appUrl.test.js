import test from 'node:test'
import assert from 'node:assert/strict'
import { cleanHost, completeUrl, domainUrl, isLanIp, portHost } from './appUrl.js'

test('completeUrl', () => {
  for (const [typed, want] of [
    ['kuma.example.com', 'https://kuma.example.com'],
    [' kuma.example.com/status ', 'https://kuma.example.com/status'],
    ['kuma.example.com:8443', 'https://kuma.example.com:8443'],
    ['192.168.0.252:18081', 'http://192.168.0.252:18081'],
    ['nas:5000', 'http://nas:5000'],
    ['http://kuma.example.com', 'http://kuma.example.com'],
    ['smb://nas/share', 'smb://nas/share'],
    ['mailto:a@example.com', 'mailto:a@example.com'],
    ['javascript:alert(1)', 'javascript:alert(1)'],
    ['/media/x', '/media/x'],
    ['', ''],
  ]) assert.equal(completeUrl(typed), want)
})

test('domainUrl', () => {
  assert.equal(domainUrl('  '), '')
  assert.equal(domainUrl('kuma.example.com'), 'https://kuma.example.com')
  assert.equal(domainUrl('http://kuma.example.com'), 'http://kuma.example.com')
  for (const bad of ['kuma example', 'smb://nas', 'javascript:alert(1)', 'https://']) assert.equal(domainUrl(bad), null)
})

test('portHost', () => {
  assert.equal(portHost('192.168.0.5', '10.0.0.1'), '192.168.0.5')
  assert.equal(portHost('docker.example.com', '192.168.0.5'), '192.168.0.5')
  assert.equal(portHost('docker.example.com', ''), 'docker.example.com')
  assert.equal(portHost('localhost', '192.168.0.5'), '192.168.0.5')
  assert.equal(portHost('127.0.0.1', '192.168.0.5'), '192.168.0.5')
})

test('isLanIp and cleanHost', () => {
  assert.deepEqual(['192.168.0.5', '172.20.0.1', '10.1.1.1'].map(isLanIp), [true, true, true])
  assert.deepEqual(['127.0.0.1', '100.100.1.1', '8.8.8.8', 'localhost', '10.example.com'].map(isLanIp), [false, false, false, false, false])
  assert.equal(cleanHost('http://192.168.0.5:10443/x'), '192.168.0.5')
  assert.equal(cleanHost(' nas '), 'nas')
  assert.equal(cleanHost(''), '')
  assert.equal(cleanHost('a b'), null)
})
