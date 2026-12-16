import { computed, reactive, ref } from 'vue'
import { joinPath } from '../../lib/files'

// Search by name below one folder. Results come in while the server is still looking.
export const search = reactive({ text: '', running: false, more: false, error: '' })
export const searching = computed(() => !!search.text.trim())
export const found = ref([])

let request = null

export function stopSearch() {
  request?.abort()
  request = null
  Object.assign(search, { text: '', running: false, more: false, error: '' })
  found.value = []
}

// again: the same search after something changed; the old results stay until it is done.
export async function runSearch(dir, again = false) {
  request?.abort()
  const mine = request = new AbortController()
  Object.assign(search, { running: !again, error: '' })
  let list = []
  let end = null
  try {
    const res = await fetch(`/api/files/search?path=${encodeURIComponent(dir)}&q=${encodeURIComponent(search.text)}`, { signal: mine.signal })
    if (!res.ok) throw new Error(`Request failed (${res.status})`)
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
    let rest = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      const lines = (rest + value).split('\n')
      rest = lines.pop()
      for (const line of lines) {
        const msg = JSON.parse(line)
        if (msg.error) throw new Error(msg.error)
        if (msg.done) end = msg
        if (msg.items) list = [...list, ...msg.items.map((i) => ({ ...i, path: joinPath(i.parent, i.name) }))]
      }
      if (mine === request && !again && list.length) found.value = list
    }
    if (!end) throw new Error('The connection was lost')
  } catch (e) {
    if (mine !== request) return
    search.error = e.message
  }
  if (mine !== request) return
  found.value = list
  Object.assign(search, { running: false, more: !!end?.more })
}
