import { ref } from 'vue'
import { apiFetch } from './api'
import { confirmDialog } from './confirm'

export const accountUser = ref('')

// false: the session is gone.
export async function loadAccount() {
  try {
    accountUser.value = (await apiFetch('/api/auth/account')).username || ''
  } catch (e) {
    return e.status !== 401
  }
  return true
}

// This browser only; other devices stay signed in.
export async function endSession() {
  try {
    await apiFetch('/api/auth/logout', { method: 'POST' })
  } catch { /* the session may already be gone */ }
}

// false: changed their mind.
export async function endAllSessions() {
  if (!(await confirmDialog({
    title: 'Sign out all devices?',
    message: 'Every browser, including this one, will need to sign in again.',
    confirmText: 'Sign Out All',
    danger: true,
  }))) return false
  try {
    await apiFetch('/api/auth/logout-all', { method: 'POST' })
  } catch { /* the session may already be gone */ }
  return true
}
