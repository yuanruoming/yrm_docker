import { test } from 'node:test'
import assert from 'node:assert/strict'
import { shortImage } from './image.js'

test('shortImage drops the registry and library/', () => {
  assert.equal(shortImage('lscr.io/linuxserver/qbittorrent:4.6.7-r0-ls345'), 'linuxserver/qbittorrent:4.6.7-r0-ls345')
  assert.equal(shortImage('ghcr.io/yuanruoming/yrm_docker:1'), 'yuanruoming/yrm_docker:1')
  assert.equal(shortImage('docker.io/library/nginx:alpine'), 'nginx:alpine')
  assert.equal(shortImage('registry.local:5000/app'), 'app')
  assert.equal(shortImage('localhost/app:dev'), 'app:dev')
})

test('shortImage keeps Docker Hub names and IDs', () => {
  assert.equal(shortImage('nginx'), 'nginx')
  assert.equal(shortImage('louislam/uptime-kuma:1'), 'louislam/uptime-kuma:1')
  assert.equal(shortImage('sha256:abc'), 'sha256:abc')
  assert.equal(shortImage(''), '')
})
