// Run with `npm test` (Node's built-in test runner, no extra packages).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  parseEnv, serializeEnv, sameEnv, newEntry, yamlVariables, yamlUsesEnvFile, suggestedValue, isSecretKey, KEY_RE,
} from './envfile.js'

test('untouched files are written back byte for byte', () => {
  const text = [
    '# Database',
    'DB_HOST=db',
    'export TOKEN="a b c"',
    "QUOTED='x # not a comment'",
    'INLINE=value # comment',
    '',
    'EMPTY=',
  ].join('\n') + '\n'
  assert.equal(serializeEnv(parseEnv(text)), text)
})

test('values are unquoted when read', () => {
  const items = parseEnv('A="x \\"y\\""\nB=\'z\'\nC=plain # note\n')
  const values = Object.fromEntries(items.map((it) => [it.key, it.value]))
  assert.deepEqual(values, { A: 'x "y"', B: 'z', C: 'plain' })
})

test('only edited entries are re-quoted', () => {
  const items = parseEnv('# keep\nA=1\nB="two"\n')
  items[2].value = 'has space'
  items.push(newEntry('C', "it's"))
  assert.equal(serializeEnv(items), "# keep\nA=1\nB='has space'\nC=\"it's\"\n")
})

test('CRLF files are read', () => {
  const items = parseEnv('A=1\r\nB=2\r\n')
  assert.deepEqual(items.map((it) => it.key), ['A', 'B'])
  assert.equal(items[1].value, '2')
})

test('variables used in the compose file, with defaults', () => {
  const yaml = [
    'services:',
    '  app:',
    '    image: app:${TAG:-latest}',
    '    environment:',
    '      PASSWORD: ${DB_PASSWORD}',
    '      HOME_DIR: $HOME_DIR',
    '      LITERAL: $$NOT_A_VAR',
    '      OTHER: ${OTHER-fallback}',
    '      REQ: ${REQ:?must be set}',
  ].join('\n')
  const vars = yamlVariables(yaml)
  assert.deepEqual([...vars.keys()].sort(), ['DB_PASSWORD', 'HOME_DIR', 'OTHER', 'REQ', 'TAG'])
  assert.equal(vars.get('TAG'), 'latest')
  assert.equal(vars.get('OTHER'), 'fallback')
  assert.equal(vars.get('DB_PASSWORD'), '')
  assert.equal(vars.get('REQ'), '')
})

test('env_file: .env is detected', () => {
  assert.equal(yamlUsesEnvFile('services:\n  a:\n    env_file: .env\n'), true)
  assert.equal(yamlUsesEnvFile('services:\n  a:\n    env_file:\n      - ./other.env\n'), false)
  assert.equal(yamlUsesEnvFile('services:\n  a:\n    env_file:\n      - .env\n'), true)
})

test('suggested values', () => {
  assert.equal(suggestedValue('TAG', 'latest'), 'latest')
  assert.equal(suggestedValue('PUID'), '1000')
  assert.equal(suggestedValue('PGID'), '1000')
  assert.equal(suggestedValue('ANYTHING'), '')
})

test('secret names and valid keys', () => {
  for (const k of ['DB_PASSWORD', 'API_TOKEN', 'SECRET', 'PRIVATE_KEY']) assert.equal(isSecretKey(k), true, k)
  for (const k of ['TZ', 'PORT', 'USER']) assert.equal(isSecretKey(k), false, k)
  assert.equal(KEY_RE.test('GOOD_NAME1'), true)
  assert.equal(KEY_RE.test('1BAD'), false)
  assert.equal(KEY_RE.test('BAD-NAME'), false)
})

test('opening a file is not an edit, whatever its line endings', () => {
  for (const text of ['', '\n', 'A=1', 'A=1\n', 'A=1\r\nB=2', 'A=1\r\nB=2\r\n', '# note\n\nA="x"\n\n']) {
    assert.ok(sameEnv(serializeEnv(parseEnv(text)), text), JSON.stringify(text))
  }
  assert.ok(!sameEnv('A=1', 'A=2'))
  assert.ok(!sameEnv('A=1\n', 'A=1\nB=2\n'))
})
