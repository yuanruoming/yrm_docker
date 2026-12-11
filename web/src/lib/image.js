// Image name without its registry: "lscr.io/linuxserver/qbittorrent:4.6" →
// "linuxserver/qbittorrent:4.6", "docker.io/library/nginx" → "nginx".
// The registry is the first part only when it looks like a host (has . or :, or is localhost).
export function shortImage(ref = '') {
  if (!ref || ref.startsWith('sha256:')) return ref
  let s = ref
  const slash = s.indexOf('/')
  if (slash > 0) {
    const first = s.slice(0, slash)
    if (first.includes('.') || first.includes(':') || first === 'localhost') s = s.slice(slash + 1)
  }
  if (s.startsWith('library/')) s = s.slice('library/'.length)
  return s
}
