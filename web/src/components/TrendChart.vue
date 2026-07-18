<template><div ref="el" style="height:280px"></div></template>
<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import * as echarts from 'echarts'
const props = defineProps({ rows: { type: Array, default: () => [] }, metric: { type: String, default: 'requests' } })
const el = ref(null); let chart = null
function render() {
  if (!chart) return
  const x = props.rows.map(r => `${String(r.hour).padStart(2, '0')}:${String(r.minute).padStart(2, '0')}`)
  const y = props.rows.map(r => r[props.metric] || 0)
  chart.setOption({
    tooltip: { trigger: 'axis' },
    grid: { left: 48, right: 16, top: 24, bottom: 32 },
    xAxis: { type: 'category', data: x },
    yAxis: { type: 'value' },
    series: [{ type: 'line', smooth: true, showSymbol: false, data: y, areaStyle: { opacity: 0.15 }, lineStyle: { color: '#4299e1' }, itemStyle: { color: '#4299e1' } }],
  })
}
function resize() { chart && chart.resize() }
onMounted(() => { chart = echarts.init(el.value, 'dark'); render(); window.addEventListener('resize', resize) })
onBeforeUnmount(() => { window.removeEventListener('resize', resize); chart && chart.dispose() })
watch(() => props.rows, render, { deep: true })
</script>
