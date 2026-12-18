import { computed, ref } from 'vue'
import { apiFetch } from './api'

export const saved = ref(null) // config as stored on the server

export const configured = computed(() => !!(saved.value?.token && saved.value?.chatId))
export const status = computed(() => {
  if (!configured.value) return 'Not set up'
  if (!saved.value.enabled) return 'Paused'
  return saved.value.chatName ? `On · sends to ${saved.value.chatName}` : 'On'
})

export async function loadNotifications() {
  saved.value = await apiFetch('/api/notifications')
}
