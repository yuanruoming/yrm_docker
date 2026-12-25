<script setup>
// Settings on the phone: a list, and every entry is a page of its own.
// No wallpapers here: the phone does not show them.
import { computed, ref, watch } from 'vue'
import AboutPage from '../AboutPage.vue'
import AppIcon from '../AppIcon.vue'
import BackupsPage from '../backup/BackupsPage.vue'
import { openNew, running, usable } from '../backup/useBackups'
import Icon from '../Icon.vue'
import NotificationsPage from '../NotificationsPage.vue'
import PhoneRow from './PhoneRow.vue'
import PhoneScreen from './PhoneScreen.vue'
import AccountDialog from '../settings/AccountDialog.vue'
import CategoryDialog from '../settings/CategoryDialog.vue'
import ServerAddressDialog from '../settings/ServerAddressDialog.vue'
import { about, loadAbout } from '../../lib/about'
import { accountUser, endAllSessions, endSession, loadAccount } from '../../lib/account'
import { categories, groupApps } from '../../lib/categories'
import { useEscape } from '../../lib/escape'
import { openMenuForAnchor } from '../../lib/menu'
import { configured, loadNotifications, saved } from '../../lib/notifications'
import { serverAddress } from '../../lib/serverAddress'

const props = defineProps({ active: Boolean, apps: { type: Array, default: () => [] } })
const emit = defineEmits(['home', 'add-app', 'edit-app', 'app-context', 'refresh', 'logged-out'])

const page = ref('') // '' = the list
const PAGES = { account: 'Account', apps: 'Apps', notifications: 'Notifications', backup: 'Backup', about: 'About' }

function back() {
  if (page.value) page.value = ''
  else emit('home')
}
useEscape(() => props.active, back, { page: true })
defineExpose({ reset: () => { page.value = '' } })

// The pages report their own loading problems; here the value just stays empty.
watch(() => props.active, async (on) => {
  if (!on) return
  loadAbout()
  loadNotifications().catch(() => {})
  if (!(await loadAccount())) emit('logged-out')
}, { immediate: true })

const notifyState = computed(() => (!saved.value ? '' : configured.value && saved.value.enabled ? 'On' : 'Off'))

const categoryDialog = ref(null)
const appGroups = computed(() => groupApps(props.apps, categories.value, { empty: true }))

const accountDialog = ref('')
const addressDialog = ref(false)
async function signOut() {
  await endSession()
  emit('logged-out')
}
async function signOutAll() {
  if (await endAllSessions()) emit('logged-out')
}
</script>

<template>
  <div>
    <PhoneScreen v-if="!page" title="Settings">
      <div class="pu-list">
        <div class="st-me" @click="page = 'account'">
          <span class="st-avatar">{{ (accountUser || '?').charAt(0).toUpperCase() }}</span>
          <PhoneRow :title="accountUser || '…'" sub="Administrator" go />
        </div>
      </div>
      <div class="pu-list st-gap">
        <PhoneRow icon="apps" title="Apps" :value="String(apps.length)" go @click="page = 'apps'" />
        <PhoneRow icon="bell" title="Notifications" :value="notifyState" go @click="page = 'notifications'" />
        <PhoneRow icon="archive" title="Backup" go @click="page = 'backup'" />
      </div>
      <div class="pu-list st-gap">
        <PhoneRow icon="info" title="About" :value="about?.version || ''" go @click="page = 'about'" />
      </div>
    </PhoneScreen>

    <PhoneScreen v-else :key="page" :title="PAGES[page]" back @back="back">
      <template #actions>
        <button v-if="page === 'apps'" class="ps-btn" aria-label="Add App" @click="emit('add-app')"><Icon name="plus" :size="22" /></button>
        <button v-if="page === 'backup'" class="ps-btn" aria-label="New Backup" :disabled="!usable || running" @click="openNew"><Icon name="plus" :size="22" /></button>
      </template>

      <template v-if="page === 'apps'">
        <template v-for="g in appGroups" :key="g.id">
          <div v-if="g.name" class="pu-group">
            <span>{{ g.name }}</span>
            <button v-if="g.category" :aria-label="`${g.name} menu`" @click="openMenuForAnchor($event.currentTarget, categoryDialog.menu(g.category))"><Icon name="more" :size="18" /></button>
          </div>
          <div class="pu-list">
            <div v-for="a in g.apps" :key="a.id" class="st-app" @click="emit('edit-app', a)" @contextmenu="emit('app-context', $event, a)">
              <AppIcon :icon="a.icon" :name="a.name" :size="38" />
              <PhoneRow :title="a.name" :sub="a.url" go />
            </div>
            <div v-if="!g.apps.length" class="pu-empty">No apps</div>
          </div>
        </template>
        <div v-if="!appGroups.length" class="pu-list"><div class="pu-empty">No apps yet.</div></div>
      </template>

      <template v-else-if="page === 'account'">
        <div class="pu-list">
          <PhoneRow title="Username" :value="accountUser" go @click="accountDialog = 'username'" />
          <PhoneRow title="Password" value="••••••••" go @click="accountDialog = 'password'" />
          <PhoneRow title="Server address" :value="serverAddress || 'Not set'" go @click="addressDialog = true" />
        </div>
        <button class="pu-wide" @click="signOut">Sign Out</button>
        <button class="pu-wide st-red" @click="signOutAll">Sign Out All Devices</button>
      </template>

      <NotificationsPage v-else-if="page === 'notifications'" />
      <BackupsPage v-else-if="page === 'backup'" :active="active" />
      <AboutPage v-else @refresh="emit('refresh')" />
    </PhoneScreen>

    <AccountDialog v-model="accountDialog" />
    <ServerAddressDialog v-model="addressDialog" />
    <CategoryDialog ref="categoryDialog" />
  </div>
</template>

<style scoped>
.st-gap { margin-top: 14px; }
.st-red { color: #f87171; }
.st-me, .st-app { position: relative; display: flex; align-items: center; padding-left: 14px; }
.st-me > :last-child, .st-app > :last-child { flex: 1; min-width: 0; padding-left: 13px; }
.st-me:active, .st-app:active { background: var(--ph-card-2); }
.st-app + .st-app::before { content: ''; position: absolute; top: 0; left: 65px; right: 0; height: 1px; background: rgba(255, 255, 255, 0.07); }
.st-avatar { width: 42px; height: 42px; flex: none; display: grid; place-items: center; border-radius: 50%; background: linear-gradient(135deg, #3b82f6, #8b5cf6); font-size: 18px; font-weight: 600; }
/* Pages shared with the desktop: here the whole page scrolls, not the cards in it. */
.page { display: flex; flex-direction: column; gap: 14px; }
</style>
