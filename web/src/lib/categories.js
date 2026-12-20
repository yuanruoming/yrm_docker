import { ref } from 'vue'

// Categories are labels on apps: they only decide where an app is listed.
export const categories = ref([]) // [{ id, name, … }], from /api/bootstrap

const byName = (a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true })

export const sortedCategories = (list) => [...list].sort(byName)

/**
 * Apps per category as [{ id, name, category, apps }], everything by name and the apps
 * without one last as "Other". Without categories: one group without a name, in the given order.
 * empty: also list categories no app uses.
 */
export function groupApps(apps, list, { empty = false } = {}) {
  const groups = sortedCategories(list)
    .map((c) => ({ id: c.id, name: c.name, category: c, apps: apps.filter((a) => a.categoryId === c.id).sort(byName) }))
    .filter((g) => empty || g.apps.length)
  if (!groups.length) return apps.length ? [{ id: 0, name: '', category: null, apps }] : []
  const other = apps.filter((a) => !list.some((c) => c.id === a.categoryId)).sort(byName)
  if (other.length) groups.push({ id: 0, name: 'Other', category: null, apps: other })
  return groups
}
