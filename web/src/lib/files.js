// Pure helpers for the Files window (paths are the server's: always "/").

export function fileSize(bytes) {
  if (bytes < 1024) return `${Math.round(bytes)} B`
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let v = bytes
  let i = -1
  do { v /= 1024; i++ } while (v >= 1024 && i < units.length - 1)
  return `${v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)} ${units[i]}`
}

export function fileTime(iso) {
  const d = new Date(iso)
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

export const joinPath = (dir, name) => `${dir.replace(/\/+$/, '')}/${name}`
export const parentPath = (path) => path.slice(0, path.lastIndexOf('/')) || '/'

export function isWithin(path, root) {
  return path === root || path.startsWith(`${root}/`)
}

// The most specific root holding path.
export function rootOf(path, roots) {
  return roots.filter((r) => isWithin(path, r)).sort((a, b) => b.length - a.length)[0] || ''
}

const baseName = (path) => path.slice(path.lastIndexOf('/') + 1)

// "/mnt/a/photos" is shown as "photos", unless another location has the same name.
export function rootLabel(root, roots) {
  return roots.some((r) => r !== root && baseName(r) === baseName(root)) ? root : baseName(root)
}

// [{ name, path }] from the root down to path.
export function breadcrumbs(path, root, label) {
  const out = [{ name: label, path: root }]
  let cur = root
  for (const part of path.slice(root.length).split('/').filter(Boolean)) {
    cur = joinPath(cur, part)
    out.push({ name: part, path: cur })
  }
  return out
}

const KINDS = {
  image: 'jpg jpeg png gif webp bmp svg heic heif avif tif tiff raw dng cr2 nef arw',
  film: 'mp4 mkv mov avi webm m4v wmv flv m2ts mpg mpeg',
  music: 'mp3 flac wav ogg m4a aac opus wma',
  archive: 'zip rar 7z tar gz tgz bz2 xz zst iso',
  logs: 'txt md log json xml yml yaml toml ini conf cfg env csv sql sh js ts py go html css pdf doc docx xls xlsx ppt pptx',
}
const ICON_BY_EXT = {}
for (const [icon, list] of Object.entries(KINDS)) for (const ext of list.split(' ')) ICON_BY_EXT[ext] = icon

export function fileIcon(item) {
  if (item.dir) return 'folder'
  const dot = item.name.lastIndexOf('.')
  return (dot >= 0 && ICON_BY_EXT[item.name.slice(dot + 1).toLowerCase()]) || 'file'
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
const SORTS = {
  name: (a, b) => collator.compare(a.name, b.name),
  modified: (a, b) => new Date(a.modified) - new Date(b.modified),
  size: (a, b) => a.size - b.size,
}

// Folders stay on top; names sort the way people count (2 before 10).
export function sortItems(items, key, desc) {
  const by = SORTS[key]
  const dir = desc ? -1 : 1
  return [...items].sort((a, b) => (b.dir - a.dir) || dir * by(a, b) || collator.compare(a.name, b.name))
}

export function plural(n, word) {
  return `${n.toLocaleString('en-US')} ${word}${n === 1 ? '' : 's'}`
}

// Text of the delete confirmation.
export function deleteMessage(summary, usedBy) {
  const parts = []
  if (summary.dir) {
    const counts = [plural(summary.files, 'file')]
    if (summary.folders) counts.push(plural(summary.folders, 'folder'))
    parts.push(`${summary.complete ? '' : 'More than '}${counts.join(', ')} · ${fileSize(summary.bytes)}`)
  } else {
    parts.push(fileSize(summary.bytes))
  }
  if (usedBy.length) {
    const one = usedBy.length === 1
    parts.push(`${usedBy.join(', ')} ${one ? 'is' : 'are'} running and using this. Stop ${one ? 'it' : 'them'} first, or data may be damaged.`)
  }
  parts.push('This cannot be undone.')
  return parts.join('\n')
}
