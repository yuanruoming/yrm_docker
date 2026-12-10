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

test('the wallpaper selected before frames existed keeps the old position', () => {
  const s = { wallpaper_url: A, wallpaper_pos_x: '30', wallpaper_pos_y: '10', wallpaper_scale: '1.2', wallpaper_dim: '0.35' }
  assert.deepEqual(frameOf(s, A), { x: 30, y: 10, scale: 1.2, dim: 0 })
  // The old global dim is not carried over: photos show as uploaded.
  assert.deepEqual(frameOf(s, B), { x: 50, y: 50, scale: 1, dim: 0 })
})

test('bad or missing data falls back to the defaults', () => {
  assert.deepEqual(frameOf({ wallpaper_frames: 'not json' }, A), { x: 50, y: 50, scale: 1, dim: 0 })
  assert.equal(wallpaperName(A), 'a.jpg')
})
