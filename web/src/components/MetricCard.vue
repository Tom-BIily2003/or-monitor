<!-- web/src/components/MetricCard.vue -->
<template>
  <n-card size="small">
    <div style="color:#9aa4b2;font-size:13px">{{ label }}</div>
    <div style="font-size:24px;font-weight:600">{{ fmt(value) }}</div>
    <div v-if="prev !== null && prev !== undefined" :style="{ color: delta >= 0 ? '#48bb78' : '#f56565', fontSize: '12px' }">
      {{ delta >= 0 ? '▲' : '▼' }} {{ pct }}
    </div>
  </n-card>
</template>
<script setup>
import { computed } from 'vue'
const props = defineProps({ label: String, value: { type: Number, default: 0 }, prev: { type: Number, default: null } })
const delta = computed(() => (props.value || 0) - (props.prev || 0))
const pct = computed(() => {
  if (!props.prev) return props.value ? '—' : '0%'
  return (Math.abs(delta.value / props.prev) * 100).toFixed(1) + '%'
})
function fmt(n) {
  n = n || 0
  if (n >= 1e9) return (n / 1e9).toFixed(1) + 'B'
  if (n >= 1e6) return (n / 1e6).toFixed(1) + 'M'
  if (n >= 1e3) return (n / 1e3).toFixed(1) + 'K'
  return String(n)
}
</script>
