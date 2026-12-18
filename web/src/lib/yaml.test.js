import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { isYaml, yamlTokens } from './yaml.js'

// The pieces that carry a colour, without the spaces around them.
const colored = (s) => yamlTokens(s).filter(([t, v]) => t && v.trim()).map(([t, v]) => `${t}:${v.trim()}`)

test('keys, values and comments', () => {
  assert.deepEqual(colored('services:\n  app:\n    image: ghcr.io/me/app:1   # note: released'), [
    'key:services', 'key:app', 'key:image', 'value:ghcr.io/me/app:1', 'comment:# note: released',
  ])
  assert.deepEqual(colored('# build: .'), ['comment:# build: .'])
  assert.deepEqual(colored('"a b": \'c: d\''), ['key:"a b"', "value:'c: d'"])
})

test('list items', () => {
  assert.deepEqual(colored('- "0.0.0.0:80:80"\n- /data:/data\n- name: web\n- TZ=Asia/Tokyo'), [
    'value:"0.0.0.0:80:80"', 'value:/data:/data', 'key:name', 'value:web', 'value:TZ=Asia/Tokyo',
  ])
})

test('# only starts a comment after a space and outside quotes', () => {
  assert.deepEqual(colored('a: b#c'), ['key:a', 'value:b#c'])
  assert.deepEqual(colored('a: "b # c" # d'), ['key:a', 'value:"b # c"', 'comment:# d'])
  assert.deepEqual(colored("a: 'it''s # x'"), ['key:a', "value:'it''s # x'"])
  assert.deepEqual(colored("a: it's # x"), ['key:a', "value:it's", 'comment:# x'])
})

test('block text has no keys or comments in it', () => {
  assert.deepEqual(colored('run: |\n  # not a comment\n\n  b: c\nnext: d'), [
    'key:run', 'value:|', 'value:# not a comment', 'value:b: c', 'key:next', 'value:d',
  ])
})

test('flow lists and maps, also over several lines', () => {
  assert.deepEqual(colored('a: ["CMD", curl, {x: 1}]'), ['key:a', 'value:"CMD"', 'value:curl', 'key:x', 'value:1'])
  assert.deepEqual(colored('a: [\n  b,\n  http://c:80\n]\nd: ${E:-f}'), ['key:a', 'value:b', 'value:http://c:80', 'key:d', 'value:${E:-f}'])
})

test('quoted text over several lines', () => {
  assert.deepEqual(colored('a: "b\n  c: d"\ne: f'), ['key:a', 'value:"b', 'value:c: d"', 'key:e', 'value:f'])
})

test('nothing is lost, whatever the input', () => {
  const real = readFileSync(new URL('../../../docker-compose.yml', import.meta.url), 'utf8')
  const samples = [real, '', '\n\n', 'a:\r\n  - b # c\r\n', '---\na: &x !!str |\n  t\n...', '\t- :', 'a: {b: ${C}', '- - : : #', '?x: "', "}]'", '<<: *x', 'a: @b `c`']
  for (const s of samples) {
    for (let i = 0; i <= Math.min(s.length, 400); i++) {
      const part = s.slice(0, i)
      assert.equal(yamlTokens(part).map((t) => t[1]).join(''), part)
    }
    assert.equal(yamlTokens(s).map((t) => t[1]).join(''), s)
  }
})

test('a long odd line stays fast', () => {
  const start = performance.now()
  yamlTokens('a '.repeat(50_000))
  yamlTokens(`k: ${'{a: '.repeat(20_000)}`)
  yamlTokens(`"${'\\"'.repeat(50_000)}`)
  assert.ok(performance.now() - start < 1500)
})

test('isYaml', () => {
  assert.ok(isYaml('docker-compose.yml') && isYaml('A.YAML'))
  assert.ok(!isYaml('yml') && !isYaml('a.yml.bak'))
})
