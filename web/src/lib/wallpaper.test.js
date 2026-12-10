import { test } from 'node:test'
import assert from 'node:assert/strict'
import { frameOf, wallpaperName } from './wallpaper.js'

const A = '/media/wallpapers/a.jpg'
const B = '/media/wallpapers/b.jpg'

test('each wallpaper keeps its own frame', () => {
  const s = { wallpaper_frames: JSON.stringify({ 'a.jpg': { x: 20, y: 70, scale: 1.3, dim: 0.4 } }) }
  assert.deepEqual(frameOf(s, A), { x: 20, y: 70, scale: 1.3, dim: 0.4 })
  assert.deepEqual(frameOf(s, B), { x: 50, y: 50, scale: 1, dim: 0 })
})

test('missing fields of a saved frame use the defaults', () => {
  const s = { wallpaper_frames: JSON.stringify({ 'a.jpg': { x: 10 } }) }
  assert.deepEqual(frameOf(s, A), { x: 10, y: 50, scale: 1, dim: 0 })
})

test('bad or missing data falls back to the defaults', () => {
  assert.deepEqual(frameOf({ wallpaper_frames: 'not json' }, A), { x: 50, y: 50, scale: 1, dim: 0 })
  assert.equal(wallpaperName(A), 'a.jpg')
})
