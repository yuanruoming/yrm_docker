import { reactive, ref } from 'vue'
import { apiFetch } from '../../lib/api'
import { jobDone, joinPath } from '../../lib/files'
import { toast } from '../../lib/toast'

// Copy, move, compress and extract run on the server and go on when this page is closed.
// This file follows them.
export const jobs = reactive([]) // running ones, plus `speed` in bytes per second
export const changed = ref({ dirs: [], select: '' }) // replaced whenever folders changed; select: path of a new item

const INTERVAL = 700
let polling = false

export function notifyChanged(dirs, select = '') {
  changed.value = { dirs, select }
}

function finish(job) {
  if (job.state === 'error') toast.error(job.error)
  else if (job.state === 'done') toast.success(jobDone(job), { name: job.count === 1 ? job.name : '' })
  notifyChanged([job.source, job.dest], job.state === 'done' && job.result ? joinPath(job.dest, job.result) : '')
}

function update(job, now) {
  const i = jobs.findIndex((j) => j.id === job.id)
  if (job.state !== 'running') {
    if (i >= 0) jobs.splice(i, 1)
    finish(job)
    return
  }
  if (i < 0) {
    jobs.push({ ...job, speed: 0, at: now, canceling: false })
    return
  }
  const old = jobs[i]
  const speed = now > old.at ? ((job.done - old.done) / (now - old.at)) * 1000 : 0
  Object.assign(old, job, { at: now, speed: old.speed ? old.speed * 0.7 + speed * 0.3 : speed })
}

async function poll() {
  if (polling) return
  polling = true
  while (jobs.length) {
    await new Promise((r) => setTimeout(r, INTERVAL))
    let list
    try {
      list = (await apiFetch('/api/files/jobs')).jobs
    } catch (e) {
      if (e.status === 401) break
      continue // the panel is restarting or the network is gone
    }
    const now = performance.now()
    for (const known of [...jobs]) {
      const job = list.find((j) => j.id === known.id)
      if (job) {
        update(job, now)
      } else {
        jobs.splice(jobs.indexOf(known), 1)
        toast.error(`${known.name}: interrupted by a restart of the panel`)
        notifyChanged([known.source, known.dest])
      }
    }
  }
  polling = false
}

// Throws when the server refuses the request.
export async function startJob(request) {
  const job = await apiFetch('/api/files/jobs', { method: 'POST', body: JSON.stringify(request) })
  update(job, performance.now())
  poll()
}

export async function cancelJob(job) {
  job.canceling = true
  try {
    await apiFetch(`/api/files/jobs/${job.id}`, { method: 'DELETE' })
  } catch (e) {
    job.canceling = false
    toast.error(e.message)
  }
}

// After a page reload: show what is still running.
export async function resumeJobs() {
  try {
    const { jobs: list } = await apiFetch('/api/files/jobs')
    for (const job of list) if (job.state === 'running') update(job, performance.now())
    poll()
  } catch { /* the folder listing reports connection problems */ }
}
