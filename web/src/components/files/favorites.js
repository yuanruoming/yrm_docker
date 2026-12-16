import { ref } from 'vue'
import { apiFetch } from '../../lib/api'
import { toast } from '../../lib/toast'

// Folders in the sidebar, kept on the server. It also follows them when they are renamed or moved here.
export const favorites = ref([]) // paths

export const isFavorite = (path) => favorites.value.includes(path)

export async function loadFavorites() {
  try {
    favorites.value = (await apiFetch('/api/files/favorites')).favorites
  } catch { /* the folder listing reports connection problems */ }
}

export async function setFavorite(path, on) {
  try {
    favorites.value = (await apiFetch('/api/files/favorites', { method: 'PUT', body: JSON.stringify({ path, on }) })).favorites
  } catch (e) {
    toast.error(`Could not change favorites: ${e.message}`)
  }
}

export function favoriteItem(path) {
  const on = isFavorite(path)
  return { label: on ? 'Remove from Favorites' : 'Add to Favorites', icon: 'star', action: () => setFavorite(path, !on) }
}
