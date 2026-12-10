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
