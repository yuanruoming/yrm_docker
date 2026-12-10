// Each wallpaper keeps its own framing: { x, y } focus point in %, zoom and dim.
// Stored in the wallpaper_frames setting as JSON, keyed by file name.

export const DEFAULT_FRAME = { x: 50, y: 50, scale: 1, dim: 0.2 }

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

// The frame of one wallpaper. Not adjusted yet: centred, with the old global dim.
// The single wallpaper chosen before frames existed keeps its old position.
export function frameOf(settings, url) {
  const saved = parseFrames(settings.wallpaper_frames)[wallpaperName(url)]
  const dim = num(settings.wallpaper_dim, DEFAULT_FRAME.dim)
  if (saved) {
    return {
      x: num(saved.x, 50),
      y: num(saved.y, 50),
      scale: num(saved.scale, 1),
      dim: num(saved.dim, dim),
    }
  }
  if (url && url === settings.wallpaper_url) {
    return {
      x: num(settings.wallpaper_pos_x, 50),
      y: num(settings.wallpaper_pos_y, 50),
      scale: num(settings.wallpaper_scale, 1),
      dim,
    }
  }
  return { ...DEFAULT_FRAME, dim }
}

// CSS for an <img class="cover"> showing a wallpaper with its frame.
export function frameStyle(f) {
  return {
    objectPosition: `${f.x}% ${f.y}%`,
    transform: f.scale !== 1 ? `scale(${f.scale})` : 'none',
    transformOrigin: `${f.x}% ${f.y}%`,
  }
}
