import test from 'node:test'
import assert from 'node:assert/strict'

const store = { yrm_docker_app_tabs: JSON.stringify({ ids: [4, 5], active: 5 }) }
globalThis.sessionStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = v } }
const { tabs, activeTab, selectTab, closeTab, closeAllTabs, pruneTabs, hasTab } = await import('./appTabs.js')
const ids = () => tabs.value.map((t) => t.id)
const loaded = () => tabs.value.filter((t) => t.loaded).map((t) => t.id)

test('restored tabs wait until they are selected', () => {
  assert.deepEqual([ids(), activeTab.value, loaded()], [[4, 5], 5, []])
  selectTab(4)
  assert.deepEqual([ids(), activeTab.value, loaded()], [[4, 5], 4, [4]])
})

test('an app has one tab', () => {
  closeAllTabs()
  selectTab(1); selectTab(2); selectTab(3); selectTab(1)
  assert.deepEqual([ids(), activeTab.value], [[1, 2, 3], 1])
})

test('closing selects the neighbour', () => {
  closeTab(1)
  assert.equal(activeTab.value, 2)
  closeTab(3)
  assert.deepEqual([ids(), activeTab.value], [[2], 2])
  selectTab(9); closeTab(9)
  assert.equal(activeTab.value, 2)
  closeTab(2)
  assert.deepEqual([ids(), activeTab.value], [[], 0])
})

test('pruning keeps the rest and saves', () => {
  selectTab(1); selectTab(2)
  pruneTabs((id) => id !== 2)
  assert.deepEqual([ids(), activeTab.value, hasTab(2)], [[1], 1, false])
  assert.deepEqual(JSON.parse(store.yrm_docker_app_tabs), { ids: [1], active: 1 })
})
