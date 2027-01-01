import { test } from 'node:test'
import assert from 'node:assert/strict'
import { frameOf, settingsAfterUpload, uploadMessage, uploadWallpapers, wallpaperName } from './wallpaper.js'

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

test('a photo that fails does not stop the others', async () => {
  const steps = []
  const files = ['a.jpg', 'same.jpg', 'bad.gif', 'b.jpg'].map((name) => ({ name, size: 10 }))
  files.splice(1, 0, { name: 'big.jpg', size: 21 * 1024 * 1024 })
  const post = async ({ name }) => {
    assert.notEqual(name, 'big.jpg') // never sent
    if (name === 'bad.gif') throw new Error('Unsupported image format')
    return name === 'same.jpg' ? { url: A, exists: true } : { url: `/media/wallpapers/${name}` }
  }
  assert.deepEqual(await uploadWallpapers(files, post, (n) => steps.push(n)), {
    added: [A, B],
    existing: 1,
    failed: [{ name: 'big.jpg', reason: 'Larger than 20 MB' }, { name: 'bad.gif', reason: 'Unsupported image format' }],
  })
  assert.deepEqual(steps, [1, 2, 3, 4, 5])
})

test('only a photo picked alone becomes the wallpaper, new ones join the slideshow', () => {
  const still = { wallpaper_mode: 'static' }
  const slides = { wallpaper_mode: 'slideshow' }
  assert.deepEqual(settingsAfterUpload(still, [], [B], 1), { wallpaper_url: B })
  assert.deepEqual(settingsAfterUpload(still, [], [B], 2), {}) // the other one failed
  assert.deepEqual(settingsAfterUpload(slides, [], [B], 1), {}) // all are ticked already
  assert.deepEqual(settingsAfterUpload(slides, [A], [B], 1), { wallpaper_playlist: JSON.stringify([A, B]) })
})

test('what the toast says after an upload', () => {
  const say = (added, existing = 0, failed = [], applied = false) => {
    const { kind, text } = uploadMessage({ added: Array(added).fill(A), existing, failed }, applied)
    return `${kind}: ${text}`
  }
  const gif = { name: 'a.gif', reason: 'Unsupported image format' }
  const big = { name: 'b.jpg', reason: 'Larger than 20 MB' }
  assert.equal(say(1, 0, [], true), 'success: Wallpaper applied')
  assert.equal(say(1), 'success: Wallpaper added')
  assert.equal(say(5), 'success: 5 wallpapers added')
  assert.equal(say(4, 1), 'success: 4 added, 1 already exists')
  assert.equal(say(0, 1), 'info: Already added')
  assert.equal(say(0, 3), 'info: 3 already exist')
  assert.equal(say(0, 0, [gif]), 'error: Could not upload a.gif: Unsupported image format')
  assert.equal(say(0, 0, [{ ...gif, name: 'Screenshot_20261231_235959.gif' }]), 'error: Could not upload Screenshot_20261231_…: Unsupported image format')
  assert.equal(say(3, 1, [gif]), 'error: 3 added, 1 already exists. Could not upload a.gif: Unsupported image format')
  assert.equal(say(0, 0, [gif, gif, big]), 'error: Could not upload 3 photos: Unsupported image format, Larger than 20 MB')
})
