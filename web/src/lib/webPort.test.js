import test from 'node:test'
import assert from 'node:assert/strict'
import { domainCandidates, hostWebPorts, isDatabasePort, publishedWeb, webPort } from './webPort.js'

const names = (list) => domainCandidates(list).map((x) => [x.container.name, x.port])

test('webPort skips databases and unpublished ports', () => {
  assert.equal(webPort({ ports: ['3306→3306/tcp', '8080→80/tcp'] }), '8080')
  assert.equal(webPort({ ports: ['80/tcp', '53→53/udp'] }), '')
})

test('isDatabasePort', () => {
  assert.equal(isDatabasePort('5432'), true)
  assert.equal(isDatabasePort(3306), true)
  assert.equal(isDatabasePort('80'), false)
  assert.equal(isDatabasePort('9200'), false) // answers in a browser
})

test('domainCandidates', () => {
  const mysql = { name: 'mysql', ports: ['3306/tcp', '33060/tcp'] }
  assert.deepEqual(names([mysql, { name: 'pma', ports: ['8080→80/tcp'] }]), [['pma', '8080']])
  // Only reachable through a proxy
  assert.deepEqual(names([mysql, { name: 'pma', ports: ['80/tcp'] }]), [['pma', '80']])
  assert.deepEqual(names([{ ...mysql, ports: ['3306→3306/tcp'] }, { name: 'pma', ports: ['80/tcp'] }]), [['pma', '80']])
  // Nothing to go by, e.g. host networking
  assert.deepEqual(names([{ name: 'a', ports: [] }, { name: 'b' }]), [['a', ''], ['b', '']])
})

test('publishedWeb has no fallback', () => {
  const list = [{ name: 'db', ports: ['5432→5432/tcp'] }, { name: 'api', ports: ['80/tcp'] }]
  assert.deepEqual(publishedWeb(list), [])
  const web = { name: 'web', ports: ['8080→80/tcp'] }
  assert.deepEqual(publishedWeb([...list, web]), [{ container: web, port: '8080' }])
})

test('host networking uses the ports of the image', () => {
  const sync = { name: 'sync', ports: [], hostPorts: [3306, 8384, 22000] }
  assert.deepEqual(hostWebPorts(sync), ['8384', '22000'])
  assert.equal(webPort(sync), '8384')
  assert.equal(webPort({ ports: [], hostPorts: [5432] }), '')
})
