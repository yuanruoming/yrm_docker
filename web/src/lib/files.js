// Pure helpers for the Files window (paths are the server's: always "/").
import { isText, TEXT_EXT } from './textEdit.js'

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

// Folder names for the sidebar; the folder around it is added when two have the same name.
export function favoriteLabels(paths) {
  return paths.map((path) => ({
    path,
    label: paths.some((p) => p !== path && baseName(p) === baseName(path)) ? `${baseName(path)} (${baseName(parentPath(path))})` : baseName(path),
  }))
}

// Where a search result is, seen from the folder that was searched.
export const placeOf = (parent, base) => (parent === base ? '' : parent.slice(base.length + 1))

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
  image: 'jpg jpeg jfif png gif webp bmp svg heic heif avif tif tiff raw dng cr2 nef arw',
  film: 'mp4 mkv mov avi webm m4v wmv flv m2ts mpg mpeg',
  music: 'mp3 flac wav ogg m4a aac opus wma',
  archive: 'zip rar 7z tar gz tgz bz2 xz zst iso',
  logs: `pdf doc docx xls xlsx ppt pptx ${TEXT_EXT}`,
}
const ICON_BY_EXT = {}
for (const [icon, list] of Object.entries(KINDS)) for (const ext of list.split(' ')) ICON_BY_EXT[ext] = icon

export function fileIcon(item) {
  if (item.dir) return 'folder'
  const dot = item.name.lastIndexOf('.')
  return (dot >= 0 && ICON_BY_EXT[item.name.slice(dot + 1).toLowerCase()]) || 'file'
}

// Pictures the server can make a thumbnail of and the browser can show.
const PHOTO = /\.(jpe?g|jfif|png|gif|webp|bmp)$/i
export const isPhoto = (item) => !item.dir && !item.broken && !item.special && PHOTO.test(item.name)

// kind: thumb | view | picture (its size). A changed file gets a new URL, so the browser may keep the old one.
export const pictureUrl = (kind, item) =>
  `/api/files/${kind}?path=${encodeURIComponent(item.path)}&v=${item.size}-${encodeURIComponent(item.modified)}`

// How a file opens in the page: photo | video | audio | pdf | text, or '' for a download.
export function viewKind(item) {
  if (isPhoto(item)) return 'photo'
  if (item.dir || item.broken || item.special) return ''
  return { film: 'video', music: 'audio' }[fileIcon(item)] || (/\.pdf$/i.test(item.name) ? 'pdf' : isText(item.name) ? 'text' : '')
}

// Unknown files, and pictures that are written as text.
export const mayBeText = (item) =>
  !item.dir && !item.broken && !item.special && !viewKind(item) && (fileIcon(item) === 'file' || /\.svg$/i.test(item.name))

export const mediaUrl = (item) => `/api/files/media?path=${encodeURIComponent(item.path)}`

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

export function usedByMessage(names) {
  const one = names.length === 1
  return `${names.join(', ')} ${one ? 'is' : 'are'} using this. Stop ${one ? 'it' : 'them'} first.`
}

// ---- Archives ----
const ARCHIVE = /.\.(zip|7z|rar|tar|tgz|tbz2|txz|tzst|tar\.(gz|bz2|xz|zst))(\.001)?$/i

// Of an archive in several parts, only the first one can be extracted.
export function isArchive(name) {
  const part = name.match(/\.part(\d+)\.rar$/i)
  return ARCHIVE.test(name) && (!part || Number(part[1]) === 1)
}

// Suggested name for a new ZIP.
export function archiveName(items, folder) {
  if (items.length !== 1) return `${folder}.zip`
  const { name, dir } = items[0]
  const dot = name.lastIndexOf('.')
  return `${!dir && dot > 0 ? name.slice(0, dot) : name}.zip`
}

// ---- Server jobs ----
const VERBS = { copy: ['Copying', 'Copied'], move: ['Moving', 'Moved'], compress: ['Compressing', 'Compressed'], extract: ['Extracting', 'Extracted'] }
const jobItems = (job) => (job.count === 1 ? job.name : plural(job.count, 'item'))

export const jobLabel = (job) => `${VERBS[job.kind][0]} ${jobItems(job)}`

export function jobDone(job) {
  const skipped = job.skipped ? ` (${plural(job.skipped, 'special file')} skipped)` : ''
  return `${VERBS[job.kind][1]} ${jobItems(job)}${skipped}`
}

// Text of the delete confirmation.
export function deleteMessage(summary) {
  const parts = []
  if (summary.dir) {
    const counts = [plural(summary.files, 'file')]
    if (summary.folders) counts.push(plural(summary.folders, 'folder'))
    parts.push(`${summary.complete ? '' : 'More than '}${counts.join(', ')} · ${fileSize(summary.bytes)}`)
  } else {
    parts.push(fileSize(summary.bytes))
  }
  parts.push('This cannot be undone.')
  return parts.join('\n')
}
