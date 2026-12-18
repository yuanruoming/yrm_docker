<script setup>
// Change Username / Change Password.
import { reactive, ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import { accountUser } from '../../lib/account'
import { apiFetch } from '../../lib/api'
import { toast } from '../../lib/toast'

const kind = defineModel({ type: String, required: true }) // '' | 'username' | 'password'
const empty = () => ({ currentPassword: '', newUsername: '', newPassword: '', confirm: '' })
const form = reactive(empty())
const error = ref('')
const busy = ref(false)

watch(kind, () => {
  Object.assign(form, empty())
  error.value = ''
})

async function saveAccount() {
  const what = kind.value
  error.value = ''
  const body = { currentPassword: form.currentPassword, newUsername: '', newPassword: '' }
  if (what === 'username') {
    const newUsername = form.newUsername.trim()
    if (!newUsername || newUsername === accountUser.value) return (error.value = 'Enter a new username')
    if (/\s/.test(newUsername)) return (error.value = 'Username cannot contain spaces')
    body.newUsername = newUsername
  } else {
    if (form.newPassword.length < 8) return (error.value = 'New password must be at least 8 characters')
    if (form.newPassword !== form.confirm) return (error.value = 'New passwords do not match')
    body.newPassword = form.newPassword
  }
  if (!form.currentPassword) return (error.value = 'Current password is required')
  busy.value = true
  try {
    const data = await apiFetch('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify(body),
    })
    accountUser.value = data.username || accountUser.value
    kind.value = ''
    Object.assign(form, empty())
    toast.success(what === 'username' ? 'Username updated' : 'Password updated')
  } catch (e) {
    error.value = e.message || 'Update failed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseModal
    :open="!!kind"
    :title="kind === 'username' ? 'Change Username' : 'Change Password'"
    form
    :error="error"
    @close="kind = ''"
    @submit="saveAccount"
  >
    <label v-if="kind === 'username'" class="field">
      <span>New username</span>
      <input v-model="form.newUsername" class="text-in" type="text" :placeholder="accountUser" autocomplete="username" autocapitalize="off" spellcheck="false" />
    </label>
    <label class="field">
      <span>Current password</span>
      <input v-model="form.currentPassword" class="text-in" type="password" autocomplete="current-password" />
    </label>
    <template v-if="kind === 'password'">
      <label class="field">
        <span>New password <em>(at least 8 characters)</em></span>
        <input v-model="form.newPassword" class="text-in" type="password" autocomplete="new-password" />
      </label>
      <label class="field">
        <span>Confirm new password</span>
        <input v-model="form.confirm" class="text-in" type="password" autocomplete="new-password" />
      </label>
    </template>
    <template #footer>
      <button type="button" class="btn" @click="kind = ''">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy: busy }" :disabled="busy">Save</button>
    </template>
  </BaseModal>
</template>
