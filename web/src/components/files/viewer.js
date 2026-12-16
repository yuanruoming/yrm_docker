import { reactive, ref, watch } from 'vue'

// What is open above the window: 'photo' | 'video' | 'pdf' | 'text', or '' for nothing.
// list: the files of that kind in the same folder, in the order of the list.
export const viewer = reactive({ kind: '', list: [], index: 0 })

// Photos, videos and PDFs share one window size, kept for the next visit.
const MAX_KEY = 'yrm_viewer_max'
export const maximized = ref(localStorage.getItem(MAX_KEY) === '1')
watch(maximized, (on) => localStorage.setItem(MAX_KEY, on ? '1' : '0'))

// Music plays in a small card and goes on while you do something else.
export const music = reactive({ open: false, list: [], index: 0 })

export function openViewer(kind, item, list) {
  const at = { list, index: Math.max(0, list.findIndex((i) => i.path === item.path)) }
  if (kind === 'audio') Object.assign(music, at, { open: true })
  else Object.assign(viewer, at, { kind })
}
