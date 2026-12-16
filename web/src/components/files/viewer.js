import { reactive } from 'vue'

// The photo viewer: the pictures of one folder, in the order of the list.
export const viewer = reactive({ open: false, list: [], index: 0 })

export function openPhoto(item, list) {
  Object.assign(viewer, { list, index: Math.max(0, list.findIndex((i) => i.path === item.path)), open: true })
}
