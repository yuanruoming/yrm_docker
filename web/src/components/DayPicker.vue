<script setup>
// Days of the week as numbers, 0 is Sunday. One is always chosen.
import PopField from './PopField.vue'
import { DAY_SETS, daysName, toggleDay, WEEK } from '../lib/backup'

const days = defineModel({ type: Array, required: true })
</script>

<template>
  <PopField class="dp" label="Days" :text="daysName(days) || 'Custom'">
    <div class="pop-grid dp-sets">
      <button v-for="s in DAY_SETS" :key="s.name" type="button" :class="{ on: daysName(days) === s.name }" @click="days = [...s.days]">{{ s.name }}</button>
    </div>
    <div class="pop-grid dp-days">
      <button v-for="d in WEEK" :key="d.day" type="button" :class="{ on: days.includes(d.day) }" :aria-pressed="days.includes(d.day)" @click="days = toggleDay(days, d.day)">{{ d.name }}</button>
    </div>
  </PopField>
</template>

<style scoped>
.dp { width: 112px; }
.phone .dp { width: 134px; }
.dp-sets { grid-template-columns: repeat(3, 1fr); padding-bottom: 8px; border-bottom: 1px solid var(--c-border); }
.dp-days { grid-template-columns: repeat(7, 40px); padding-top: 8px; }
.large .dp-days { grid-template-columns: repeat(7, 44px); }
</style>
