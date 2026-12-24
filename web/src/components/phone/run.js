import { reactive } from 'vue'
import { issueText, summarize } from '../../lib/health'
import {
  allRunning, containersOf, portLinks, projectCount, projectKey, projectStatus, runComposeAction, runContainerAction, updatesOf,
} from '../docker/useDocker'

/** Keys of the projects and containers that are being started or stopped. */
export const busy = reactive({})

async function during(key, work) {
  if (busy[key]) return
  busy[key] = true
  try {
    await work()
  } finally {
    delete busy[key]
  }
}

export const toggleProject = (p) => during(projectKey(p), () => runComposeAction(p, allRunning(p) ? 'stop' : 'up'))
export const toggleContainer = (c) => during(c.id, () => runContainerAction(c, c.state === 'running' ? 'stop' : 'start'))

/** What a row says about a project: props of PhoneRow. */
export function projectRow(p) {
  const list = containersOf(p)
  const issue = summarize(list).issues[0]
  if (issue) return { title: p.name, dot: 'bad', sub: issueText(issue), bad: true }
  const { cls, label } = projectStatus(p)
  const ports = [...new Set(list.flatMap(portLinks).filter((l) => l.href || l.db).map((l) => `:${l.label.split('→')[0]}`))]
  const parts = [p.running ? `${label} · ${projectCount(p)}` : label]
  if (p.running && ports.length) parts.push(ports.slice(0, 2).join(' ') + (ports.length > 2 ? ` +${ports.length - 2}` : ''))
  return { title: p.name, dot: cls, sub: parts.join(' · '), note: updatesOf(p).length ? 'Update' : '' }
}
