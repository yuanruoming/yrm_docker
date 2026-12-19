<script setup>
import { ref, watch } from 'vue'
import BaseModal from '../BaseModal.vue'
import { cleanHost } from '../../lib/appUrl'
import { saveServerAddress, serverAddress } from '../../lib/serverAddress'
import { toast } from '../../lib/toast'

const open = defineModel({ type: Boolean, required: true })
const host = ref('')
const error = ref('')
const busy = ref(false)

watch(open, () => {
  host.value = serverAddress.value
  error.value = ''
})

async function save() {
  const clean = cleanHost(host.value)
  if (clean === null) return (error.value = 'Enter an IP address or host name')
  busy.value = true
  try {
    await saveServerAddress(clean)
    open.value = false
    toast.success('Saved')
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseModal :open="open" title="Server Address" form :error="error" @close="open = false" @submit="save">
    <label class="field">
      <span>IP address <em>(for port links when you use a domain)</em></span>
      <input v-model="host" class="text-in" placeholder="192.168.0.10" autocomplete="off" autocapitalize="off" spellcheck="false" />
    </label>
    <template #footer>
      <button type="button" class="btn" @click="open = false">Cancel</button>
      <button type="submit" class="btn primary" :class="{ busy }" :disabled="busy">Save</button>
    </template>
  </BaseModal>
</template>
