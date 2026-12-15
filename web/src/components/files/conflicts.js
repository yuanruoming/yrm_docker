import { reactive } from 'vue'
import { apiFetch } from '../../lib/api'

// "Already exists" dialog (rendered by FileDialogs.vue), shared by uploads, copy and move.
export const conflict = reactive({ open: false, name: '', folder: false, replace: true, more: 0, all: false })
let answer = null

export function resolveConflict(choice) {
  conflict.open = false
  answer?.(choice)
  answer = null
}

function ask(state) {
  Object.assign(conflict, state, { open: true, all: false })
  return new Promise((r) => { answer = r })
}

// What is in a folder: Map of name → is a folder.
export async function namesIn(dir) {
  const { items } = await apiFetch(`/api/files/list?path=${encodeURIComponent(dir)}`)
  return new Map(items.map((i) => [i.name, i.dir]))
}

/**
 * Asks about every name that is taken, before anything is started.
 * @param {{name: string, dir?: boolean, taken?: boolean}[]} list what is about to be created;
 *   taken is the answer of namesIn(): undefined when the name is free, else "is a folder"
 * @returns {Promise<string[]>} per item '' | 'replace' | 'keep' | 'skip'
 */
export async function askConflicts(list) {
  let left = list.filter((f) => f.taken !== undefined).length
  let always = ''
  const out = []
  for (const f of list) {
    if (f.taken === undefined) {
      out.push('')
      continue
    }
    left--
    const replace = !f.taken && !f.dir // only a file can replace a file
    let choice = always
    if (!choice || (choice === 'replace' && !replace)) {
      choice = await ask({ name: f.name, folder: f.taken, replace, more: left })
      if (conflict.all) always = choice
    }
    out.push(choice)
  }
  return out
}
