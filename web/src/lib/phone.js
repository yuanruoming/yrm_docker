import { computed, ref, watch } from 'vue'

// Phones get their own layout: a narrow screen, or a phone held sideways. Tablets and
// desktops keep the windows. CSS uses the .phone class, so the rule is only written here.
const query = window.matchMedia('(max-width: 720px), (pointer: coarse) and (max-height: 500px)')
export const isPhone = ref(query.matches)
query.addEventListener('change', (e) => { isPhone.value = e.matches })
watch(isPhone, (on) => document.documentElement.classList.toggle('phone', on), { immediate: true })

// A phone freezes pages in the background and drops their connections. Live data pauses
// there and starts fresh on return; desktop tabs simply keep going.
const visible = ref(document.visibilityState === 'visible')
document.addEventListener('visibilitychange', () => { visible.value = document.visibilityState === 'visible' })
export const onScreen = computed(() => visible.value || !isPhone.value)
