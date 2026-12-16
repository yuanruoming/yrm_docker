// 65 → "1:05", 3665 → "1:01:05"
export function clock(seconds) {
  const s = Math.max(0, Math.floor(seconds || 0))
  const two = (n) => String(n).padStart(2, '0')
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  return h ? `${h}:${two(m)}:${two(s % 60)}` : `${m}:${two(s % 60)}`
}

// code: MediaError.code, or 0 when there is sound but no picture.
export function playerError(code) {
  if (code === 2) return 'The connection was lost.'
  if (code === 0) return 'This browser can play only the sound of this video, not the picture. Its format is often H.265 (HEVC).'
  return 'This browser cannot play this file. The format is not supported or the file is damaged.'
}
