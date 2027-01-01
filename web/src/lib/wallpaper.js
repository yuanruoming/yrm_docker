// Each wallpaper keeps its own framing: { x, y } focus point in %, zoom and dim.
// Stored in the wallpaper_frames setting as JSON, keyed by file name.

// No dim unless a photo is given one: wallpapers show as uploaded.
export const DEFAULT_FRAME = { x: 50, y: 50, scale: 1, dim: 0 }

export function wallpaperName(url) {
  return (url || '').split('/').pop()
}

export function parseFrames(raw) {
  try {
    const v = JSON.parse(raw || '{}')
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {}
  } catch {
    return {}
  }
}

const num = (v, fallback) => (Number.isFinite(Number(v)) && v !== '' && v != null ? Number(v) : fallback)

// The frame of one wallpaper; one never adjusted is centred, without dim.
export function frameOf(settings, url) {
  const saved = parseFrames(settings.wallpaper_frames)[wallpaperName(url)]
  if (!saved) return { ...DEFAULT_FRAME }
  return {
    x: num(saved.x, DEFAULT_FRAME.x),
    y: num(saved.y, DEFAULT_FRAME.y),
    scale: num(saved.scale, DEFAULT_FRAME.scale),
    dim: num(saved.dim, DEFAULT_FRAME.dim),
  }
}

// CSS for an <img class="cover"> showing a wallpaper with its frame.
export function frameStyle(f) {
  return {
    objectPosition: `${f.x}% ${f.y}%`,
    transform: f.scale !== 1 ? `scale(${f.scale})` : 'none',
    transformOrigin: `${f.x}% ${f.y}%`,
  }
}

// ---- Upload ----
export const WALLPAPER_TYPES = '.jpg,.jpeg,.png,.webp,.avif'
const MAX_SIZE = 20 * 1024 * 1024

// One after another; a photo that fails does not stop the others.
// post(file) → { url, exists }, onStep(n) is called before photo n.
export async function uploadWallpapers(files, post, onStep = () => {}) {
  const result = { added: [], existing: 0, failed: [] }
  for (const [i, file] of files.entries()) {
    onStep(i + 1)
    try {
      // The server cuts the connection of a file this big, so the browser has no reason to show.
      if (file.size > MAX_SIZE) throw new Error('Larger than 20 MB')
      const { url, exists } = await post(file)
      if (exists) result.existing++
      else result.added.push(url)
    } catch (e) {
      result.failed.push({ name: file.name, reason: e.message })
    }
  }
  return result
}

// The settings that change after an upload. Only a photo picked alone becomes the wallpaper.
export function settingsAfterUpload(settings, playlist, added, picked) {
  const out = {}
  if (picked === 1 && settings.wallpaper_mode !== 'slideshow') out.wallpaper_url = added[0]
  // An empty playlist means all of them.
  if (playlist.length) out.wallpaper_playlist = JSON.stringify([...playlist, ...added])
  return out
}

// { kind, text } of the toast that ends an upload.
export function uploadMessage({ added, existing, failed }, applied) {
  const picked = added.length + existing + failed.length
  const parts = []
  if (added.length) parts.push(`${added.length} added`)
  if (existing) parts.push(`${existing} already ${existing === 1 ? 'exists' : 'exist'}`)
  const done = parts.join(', ')
  if (failed.length) {
    const { name } = failed[0]
    // A long name would push the reason out of the toast.
    const what = failed.length > 1 ? `${failed.length} photos` : name.length > 24 ? `${name.slice(0, 20)}…` : name
    const why = [...new Set(failed.map((f) => f.reason))].join(', ')
    return { kind: 'error', text: `${done ? `${done}. ` : ''}Could not upload ${what}: ${why}` }
  }
  if (!added.length) return { kind: 'info', text: picked === 1 ? 'Already added' : done }
  if (picked === 1) return { kind: 'success', text: applied ? 'Wallpaper applied' : 'Wallpaper added' }
  return { kind: 'success', text: existing ? done : `${added.length} wallpapers added` }
}
