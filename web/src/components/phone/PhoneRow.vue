<script setup>
// One row of a .pu-list: dot or icon, name with a line below it, and something at the end.
import Icon from '../Icon.vue'

defineProps({
  title: { type: String, required: true },
  sub: { type: String, default: '' },
  bad: Boolean, // sub describes a problem
  note: { type: String, default: '' }, // highlighted end of the line below the name
  dot: { type: String, default: null },
  icon: { type: String, default: '' },
  value: { type: String, default: '' },
  href: { type: String, default: '' },
  db: Boolean, // a database port: nothing to open
  go: Boolean, // opens a page
  wrap: Boolean, // long paths: show all of it
})
</script>

<template>
  <component
    :is="href ? 'a' : 'div'"
    class="pr"
    :class="{ wrap, tap: go || href, dotted: dot !== null, iconed: icon }"
    :href="href || undefined"
    :target="href ? '_blank' : undefined"
    :rel="href ? 'noopener' : undefined"
  >
    <i v-if="dot !== null" class="pu-dot" :class="dot"></i>
    <Icon v-if="icon" :name="icon" :size="20" class="pr-icon" />
    <span class="pr-main">
      <b>{{ title }}</b>
      <small v-if="sub || note" :class="{ bad }">{{ sub }}<em v-if="note">{{ sub ? ' · ' : '' }}{{ note }}</em></small>
    </span>
    <span v-if="value" class="pr-value">{{ value }}</span>
    <slot />
    <Icon v-if="href" name="link" :size="15" class="pr-go" />
    <Icon v-else-if="db" name="database" :size="15" class="pr-go db" />
    <Icon v-else-if="go" name="forward" :size="17" class="pr-go" />
  </component>
</template>

<style scoped>
.pr { --left: 16px; position: relative; display: flex; align-items: center; gap: 13px; min-height: 60px; padding: 9px 12px 9px 16px; color: inherit; text-decoration: none; }
.pr.dotted { --left: 38px; }
.pr.iconed { --left: 49px; }
.pr + .pr::before { content: ''; position: absolute; top: 0; left: var(--left); right: 0; height: 1px; background: rgba(255, 255, 255, 0.07); }
.pr.tap:active { background: var(--ph-card-2); }
.pr-icon { color: var(--c-text-2); }
.pr-main { flex: 1; min-width: 0; }
.pr-main b, .pr-main small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.pr-main b { font-size: 15.5px; font-weight: 500; line-height: 1.35; }
.pr-main small { margin-top: 1px; font-size: 13px; color: var(--c-text-3); }
.pr.wrap b, .pr.wrap small { white-space: normal; word-break: break-word; }
.pr-main small.bad { color: #f87171; }
.pr-main em { font-style: normal; color: var(--c-accent-text); }
.pr-value { flex: 0 1 auto; max-width: 65%; text-align: right; word-break: break-word; font-size: 14px; color: var(--c-text-2); }
.pr-go { color: #566176; }
.pr-go.db { color: var(--c-db-text); }
.pr :deep(.am-btn) { width: 42px; height: 42px; margin: 0 -6px 0 -4px; border: none; border-radius: 50%; background: none; }
</style>
