import { computed, reactive } from 'vue'
import { apiFetch, getCsrfToken } from '../../lib/api'
import { joinPath, parentPath, plural } from '../../lib/files'
import { toast } from '../../lib/toast'
import { askConflicts, namesIn } from './conflicts'
import { notifyChanged } from './jobs'

// Uploads run one file at a time, in chunks. After a broken connection the server says
// how much it has and the upload continues from there; choosing the same file again
// after a page reload does the same.
const CHUNK = 16 * 1024 * 1024
const STALL = 60 * 1000 // no progress for this long: the connection is dead
const MAX_CONFLICTS = 8

// state: queued | uploading | waiting (connection lost) | error; finished ones leave the list
export const uploads = reactive([])
const uploading = computed(() => uploads.some((u) => ['queued', 'uploading', 'waiting'].includes(u.state)))

export const batch = reactive({ total: 0, done: 0 }) // for "2 of 5"

let seq = 0
let running = false

// Waits, but not longer than the network needs to come back.
const pause = (ms) => new Promise((r) => {
  const done = () => {
    clearTimeout(timer)
    window.removeEventListener('online', done)
    r()
  }
  const timer = setTimeout(done, ms)
  window.addEventListener('online', done)
})
const post = (path, body) => apiFetch(path, { method: 'POST', body: JSON.stringify(body) })

// Every question is asked before the first byte is sent, so the uploads can be left alone.
async function queue(list) { // [{ dir, file, taken }]
  const answers = await askConflicts(list.map(({ file, taken }) => ({ name: file.name, taken })))
  list.forEach(({ dir, file }, i) => {
    if (answers[i] === 'skip') return
    batch.total++
    uploads.push({
      key: ++seq, file, dir, name: file.name, size: file.size, conflict: answers[i],
      sent: 0, speed: 0, state: 'queued', error: '', id: '', canceled: false, xhr: null,
    })
  })
  pump()
}

export async function addUploads(dir, files) {
  try {
    const taken = await namesIn(dir)
    await queue(files.map((file) => ({ dir, file, taken: taken.get(file.name) })))
  } catch (e) {
    toast.error(e.message)
  }
}

// Folders: { dirs, files } from drop.js. Folders that already exist are filled up.
export async function addUploadTree(base, { dirs, files }) {
  const inBase = (rel) => (rel ? joinPath(base, rel) : base)
  const taken = new Map() // folder → names, only for folders that were there before
  let current = base
  try {
    taken.set('', await namesIn(base))
    for (const rel of dirs) {
      const dir = current = inBase(rel)
      try {
        await post('/api/files/mkdir', { dir: parentPath(dir), name: dir.slice(dir.lastIndexOf('/') + 1) })
        notifyChanged([parentPath(dir)])
      } catch (e) {
        if (!e.data?.exists) throw e
        taken.set(rel, await namesIn(dir))
      }
    }
  } catch (e) {
    toast.error(`Could not prepare ${current}: ${e.message}`)
    return
  }
  await queue(files.map(({ dir, file }) => ({ dir: inBase(dir), file, taken: taken.get(dir)?.get(file.name) })))
}

async function pump() {
  if (running) return
  running = true
  for (;;) {
    const item = uploads.find((u) => u.state === 'queued')
    if (!item) break
    if (await run(item)) batch.done++
    else if (item.canceled) batch.total--
  }
  running = false
  const failed = uploads.filter((u) => u.state === 'error').length
  if (batch.done) toast.success(`Uploaded ${plural(batch.done, 'file')}`)
  if (failed) toast.error(`${plural(failed, 'upload')} failed`)
  Object.assign(batch, { total: failed, done: 0 })
}

const describe = (u) => ({ dir: u.dir, name: u.name, size: u.size, modified: u.file.lastModified, conflict: u.conflict })

// A file that was changed or deleted after it was chosen looks like a lost connection.
const readable = (file) => file.slice(0, 1).arrayBuffer().then(() => true, () => false)

// A lost connection is retried for as long as the page is open, "out of step" answers a
// few times. Refusals (disk full, no permission, …) are final. After signing in again in
// another tab the token is old: starting again gets the new one.
const isOffline = (e) => !e.status || [408, 502, 503, 504].includes(e.status)
const isOutOfStep = (e) => (e.status === 409 && !e.data?.exists) || e.data?.error === 'invalid csrf token'

// Resolves true when the file has been uploaded.
async function run(u) {
  let failures = 0
  let conflicts = 0
  while (!u.canceled) {
    u.state = 'uploading'
    try {
      const { id, offset } = await post('/api/files/upload/start', describe(u))
      u.id = id
      u.sent = offset
      while (u.sent < u.size && !u.canceled) {
        u.sent = await sendChunk(u, u.sent)
        failures = conflicts = 0
      }
      if (u.canceled) break
      await post('/api/files/upload/finish', describe(u))
      uploads.splice(uploads.indexOf(u), 1)
      notifyChanged([u.dir])
      return true
    } catch (e) {
      if (u.canceled) break
      if (!isOffline(e) && !(isOutOfStep(e) && ++conflicts <= MAX_CONFLICTS)) {
        u.state = 'error'
        u.error = e.message
        return false
      }
      if (!await readable(u.file)) {
        if (u.canceled) break
        u.state = 'error'
        u.error = 'The file was changed or deleted'
        return false
      }
      failures++
      u.state = 'waiting'
      u.speed = 0
      await pause(Math.min(2 ** (failures - 1), 30) * 1000)
    }
  }
  discard(u) // again: the part file may have been created after the cancel
  return false
}

function sendChunk(u, offset) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    u.xhr = xhr
    const started = performance.now()
    let stall = 0
    const alive = () => {
      clearTimeout(stall)
      stall = setTimeout(() => xhr.abort(), STALL)
    }
    xhr.open('PUT', `/api/files/upload/${u.id}?dir=${encodeURIComponent(u.dir)}&offset=${offset}`)
    xhr.setRequestHeader('X-CSRF-Token', getCsrfToken())
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    xhr.upload.onprogress = (e) => {
      alive()
      u.sent = offset + e.loaded
      const sec = (performance.now() - started) / 1000
      if (sec > 0.2) u.speed = e.loaded / sec
    }
    xhr.onloadend = () => clearTimeout(stall)
    xhr.onload = () => {
      let data = {}
      try { data = JSON.parse(xhr.responseText) } catch { /* a proxy's error page */ }
      if (xhr.status === 200 && data.offset !== undefined) return resolve(data.offset)
      if (xhr.status === 200) return reject(new Error('No valid answer from the server'))
      const msg = data.error || `Upload failed (${xhr.status})`
      reject(Object.assign(new Error(msg.charAt(0).toUpperCase() + msg.slice(1)), { status: xhr.status, data }))
    }
    xhr.onerror = xhr.onabort = () => reject(new Error('Connection lost'))
    alive()
    xhr.send(u.file.slice(offset, offset + CHUNK))
  })
}

async function discard(u) {
  const i = uploads.findIndex((x) => x.key === u.key)
  if (i >= 0) uploads.splice(i, 1)
  if (!u.id) return
  try {
    await apiFetch(`/api/files/upload/${u.id}?dir=${encodeURIComponent(u.dir)}`, { method: 'DELETE' })
  } catch { /* the server drops it after a week */ }
}

export function cancelUpload(u) {
  u.canceled = true
  if (u.state === 'queued' || u.state === 'error') batch.total-- // a running one is counted in pump()
  u.xhr?.abort()
  discard(u)
}

export function cancelAllUploads() {
  for (const u of [...uploads].reverse()) cancelUpload(u)
}

export function retryUpload(u) {
  u.state = 'queued'
  u.error = ''
  pump()
}

window.addEventListener('beforeunload', (e) => {
  if (uploading.value) e.preventDefault()
})
