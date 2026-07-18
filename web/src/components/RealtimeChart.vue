<template>
  <div>
    <div style="color:#9aa4b2;font-size:12px;margin-bottom:4px">（全站汇总）</div>
    <div ref="el" style="height:220px"></div>
  </div>
</template>
<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue'
import * as echarts from 'echarts'
import { api } from '../api.js'
defineProps({ site: [String, Number] })
const el = ref(null); let chart = null; let timer = null
async function load() {
  try {
    const r = await api.realtime(0)
    const pts = r.points || []
    const x = pts.map(p => new Date(p.ts * 1000).toLocaleTimeString())
    chart.setOption({
      tooltip: { trigger: 'axis' },
      grid: { left: 48, right: 16, top: 24, bottom: 32 },
      xAxis: { type: 'category', data: x },
      yAxis: { type: 'value' },
      series: [{ type: 'line', name: 'QPS', smooth: true, showSymbol: false, data: pts.map(p => p.requests), lineStyle: { color: '#48bb78' }, itemStyle: { color: '#48bb78' } }],
    })
  } catch (e) { /* ignore realtime errors */ }
}
onMounted(() => { chart = echarts.init(el.value, 'dark'); load(); timer = setInterval(load, 5000) })
onBeforeUnmount(() => { clearInterval(timer); chart && chart.dispose() })
</script>
