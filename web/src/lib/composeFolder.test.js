import test from 'node:test'
import assert from 'node:assert/strict'
import { cleanDir, folderName } from './composeFolder.js'

const services = 'services:\n  # the database\n  db:\n    image: postgres:17\n  web:\n    image: nginx\n'

test('folderName: the project name wins over the first service', () => {
  assert.equal(folderName(`name: transfer\n\n${services}`), 'transfer')
  assert.equal(folderName(`${services}\nname: "My App" # comment\n`), 'myapp')
  assert.equal(folderName("name: 'yrm_docker'\r\nservices:\r\n  a:\r\n"), 'yrm_docker')
  assert.equal(folderName(`name: transfer # mine\n${services}`), 'transfer')
})

test('folderName: falls back to the first service', () => {
  assert.equal(folderName(services), 'db')
  assert.equal(folderName(`name:\n${services}`), 'db')
  assert.equal(folderName(`name: \${PROJECT}\n${services}`), 'db')
  // Not the project's name
  assert.equal(folderName('services:\n  web:\n    name: x\n'), 'web')
  assert.equal(folderName('volumes:\n  data:\n    name: x\nservices:\n  web:\n'), 'web')
})

test('folderName: nothing to go by', () => {
  assert.equal(folderName(''), '')
  assert.equal(folderName('services:\nvolumes:\n  data:\n'), '')
})

test('cleanDir', () => {
  assert.equal(cleanDir(' /docker//app/ '), '/docker/app')
  assert.equal(cleanDir('/docker/app'), '/docker/app')
  assert.equal(cleanDir('/'), '/')
})
