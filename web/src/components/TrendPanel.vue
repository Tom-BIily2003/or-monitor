<!-- web/src/components/TrendPanel.vue -->
<template>
  <n-card size="small">
    <div style="display:flex;gap:16px;align-items:center;margin-bottom:8px;flex-wrap:wrap">
      <n-radio-group v-model:value="metric" size="small" @update:value="load">
        <n-radio-button value="requests">请求</n-radio-button>
        <n-radio-button value="pv">PV</n-radio-button>
        <n-radio-button value="uv">UV</n-radio-button>
        <n-radio-button value="bytes">流量</n-radio-button>
        <n-radio-button value="spider">蜘蛛</n-radio-button>
      </n-radio-group>
      <n-radio-group v-model:value="gran" size="small" @update:value="load">
        <n-radio-button value="minute">分</n-radio-button>
        <n-radio-button value="hour">时</n-radio-button>
        <n-radio-button value="day">天</n-radio-button>
      </n-radio-group>
      <n-tag v-if="approximate" type="warning" size="small">UV 近似</n-tag>
    </div>
    <div ref="el" style="height:300px"></div>
  </n-card>
</template>
<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import * as echarts from 'echarts'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const props = defineProps({ site: { type: [String, Number], default: 'all' } })
const state = useAppState()
const metric = ref('requests'); const gran = ref('minute'); const approximate = ref(false)
const el = ref(null); let chart = null
async function load() {
  if (!chart) return
  try {
    const cur = await api.trend(props.site, state.start, state.end, gran.value)
    const prev = await api.trend(props.site, shiftDateInt(state.start, -1), shiftDateInt(state.end, -1), gran.value)
    approximate.value = !!cur.approximate && metric.value === 'uv'
    const rows = cur.rows || []; const prows = prev.rows || []
    const x = rows.map(r => new Date(r.ts * 1000).toLocaleString())
    chart.setOption({
      tooltip: { trigger: 'axis' },
      legend: { data: ['当期', '前一天'], textStyle: { color: '#ccc' } },
      grid: { left: 56, right: 16, top: 32, bottom: 32 },
      xAxis: { type: 'category', data: x },
      yAxis: { type: 'value' },
      series: [
        { name: '当期', type: 'line', smooth: true, showSymbol: false, data: rows.map(r => r[metric.value] || 0), lineStyle: { color: '#4299e1' }, itemStyle: { color: '#4299e1' }, areaStyle: { opacity: 0.12 } },
        { name: '前一天', type: 'line', smooth: true, showSymbol: false, data: prows.map(r => r[metric.value] || 0), lineStyle: { color: '#a0aec0', type: 'dashed' }, itemStyle: { color: '#a0aec0' } },
      ],
    }, true)
  } catch (e) { /* ignore */ }
}
function resize() { chart && chart.resize() }
onMounted(() => { chart = echarts.init(el.value, 'dark'); load(); window.addEventListener('resize', resize) })
onBeforeUnmount(() => { window.removeEventListener('resize', resize); chart && chart.dispose() })
watch(() => [state.start, state.end, props.site], load)
</script>
