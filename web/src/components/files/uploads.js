import { computed, reactive, ref } from 'vue'
import { apiFetch, getCsrfToken } from '../../lib/api'
import { plural } from '../../lib/files'
import { toast } from '../../lib/toast'

// Uploads run one file at a time, in chunks. After a broken connection the server says
// how much it has and the upload continues from there; choosing the same file again
// after a page reload does the same.
const CHUNK = 16 * 1024 * 1024
const STALL = 60 * 1000 // no progress for this long: the connection is dead
const MAX_CONFLICTS = 8

// state: queued | uploading | waiting (connection lost) | error | done
export const uploads = reactive([])
export const uploaded = ref({ dir: '' }) // replaced after each finished file, so lists can reload
const uploading = computed(() => uploads.some((u) => ['queued', 'uploading', 'waiting'].includes(u.state)))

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

// ---- Name already taken ----
export const conflict = reactive({ open: false, name: '', folder: false, more: 0, all: false })
let answerConflict = null

export function resolveConflict(choice) {
  conflict.open = false
  answerConflict?.(choice)
  answerConflict = null
}

function askConflict(name, folder, more) {
  Object.assign(conflict, { open: true, name, folder, more, all: false })
  return new Promise((r) => { answerConflict = r })
}

// Every question is asked before the first byte is sent, so the uploads can be left alone.
export async function addUploads(dir, files) {
  let taken
  try {
    const data = await apiFetch(`/api/files/list?path=${encodeURIComponent(dir)}`)
    taken = new Map(data.items.map((i) => [i.name, i.dir]))
  } catch (e) {
    toast.error(e.message)
    return
  }
  let left = files.filter((f) => taken.has(f.name)).length
  let always = '' // the answer given with "Do this for the others"
  for (const file of files) {
    let choice = ''
    if (taken.has(file.name)) {
      left--
      const folder = taken.get(file.name)
      // A folder cannot be replaced by a file.
      if (always && !(folder && always === 'replace')) {
        choice = always
      } else {
        choice = await askConflict(file.name, folder, left)
        if (conflict.all) always = choice
      }
      if (choice === 'skip') continue
    }
    uploads.push({
      key: ++seq, file, dir, name: file.name, size: file.size, conflict: choice,
      sent: 0, speed: 0, state: 'queued', error: '', id: '', canceled: false, xhr: null,
    })
  }
  pump()
}

async function pump() {
  if (running) return
  running = true
  let done = 0
  for (;;) {
    const item = uploads.find((u) => u.state === 'queued')
    if (!item) break
    await run(item)
    if (item.state === 'done') done++
  }
  running = false
  const failed = uploads.filter((u) => u.state === 'error').length
  if (done) toast.success(`Uploaded ${plural(done, 'file')}`)
  if (failed) toast.error(`${plural(failed, 'upload')} failed`)
  for (let i = uploads.length - 1; i >= 0; i--) if (uploads[i].state === 'done') uploads.splice(i, 1)
}

const describe = (u) => ({ dir: u.dir, name: u.name, size: u.size, modified: u.file.lastModified, conflict: u.conflict })

// A lost connection is retried for as long as the page is open, "out of step" answers a
// few times. Refusals (disk full, no permission, …) are final.
const isOffline = (e) => !e.status || [408, 502, 503, 504].includes(e.status)
const isOutOfStep = (e) => e.status === 409 && !e.data?.exists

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
      u.state = 'done'
      uploaded.value = { dir: u.dir }
      return
    } catch (e) {
      if (u.canceled) break
      if (!isOffline(e) && !(isOutOfStep(e) && ++conflicts <= MAX_CONFLICTS)) {
        u.state = 'error'
        u.error = e.message
        return
      }
      failures++
      u.state = 'waiting'
      u.speed = 0
      await pause(Math.min(2 ** (failures - 1), 30) * 1000)
    }
  }
  discard(u) // again: the part file may have been created after the cancel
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
      if (xhr.status === 200) return resolve(data.offset)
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
  u.xhr?.abort()
  discard(u)
}

export function retryUpload(u) {
  u.state = 'queued'
  u.error = ''
  pump()
}

window.addEventListener('beforeunload', (e) => {
  if (uploading.value) e.preventDefault()
})
