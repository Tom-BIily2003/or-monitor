<!-- web/src/components/RealtimeMini.vue -->
<template>
  <n-card size="small" title="实时（秒级）">
    <div style="display:flex;gap:16px;flex-wrap:wrap">
      <div style="flex:1;min-width:300px"><div ref="qEl" style="height:200px"></div></div>
      <div style="flex:1;min-width:300px"><div ref="bEl" style="height:200px"></div></div>
    </div>
    <div style="display:flex;gap:24px;margin-top:8px;align-items:flex-end">
      <n-statistic label="10 分钟活跃用户" :value="activeTotal" />
      <div ref="aEl" style="height:80px;flex:1"></div>
    </div>
  </n-card>
</template>
<script setup>
import { ref, onMounted, onBeforeUnmount, watch } from 'vue'
import * as echarts from 'echarts'
import { api } from '../api.js'
const props = defineProps({ site: { type: [String, Number], required: true } })
const qEl = ref(null), bEl = ref(null), aEl = ref(null)
let qc = null, bc = null, ac = null, timer = null
const activeTotal = ref(0)
async function load() {
  try {
    const r = await api.realtime(props.site)
    const secs = r.seconds || []
    const x = secs.map(p => new Date(p.ts * 1000).toLocaleTimeString())
    qc && qc.setOption({
      tooltip: { trigger: 'axis' }, grid: { left: 44, right: 44, top: 28, bottom: 24 },
      legend: { data: ['QPS', '平均耗时ms'], textStyle: { color: '#ccc' } },
      xAxis: { type: 'category', data: x }, yAxis: [{ type: 'value' }, { type: 'value' }],
      series: [
        { name: 'QPS', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.qps), lineStyle: { color: '#48bb78' }, itemStyle: { color: '#48bb78' } },
        { name: '平均耗时ms', type: 'line', yAxisIndex: 1, smooth: true, showSymbol: false, data: secs.map(p => p.avg_take_ms), lineStyle: { color: '#ed8936' }, itemStyle: { color: '#ed8936' } },
      ],
    }, true)
    bc && bc.setOption({
      tooltip: { trigger: 'axis' }, grid: { left: 56, right: 16, top: 28, bottom: 24 },
      legend: { data: ['上行', '下行'], textStyle: { color: '#ccc' } },
      xAxis: { type: 'category', data: x }, yAxis: { type: 'value' },
      series: [
        { name: '上行', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.up_bytes), lineStyle: { color: '#4299e1' }, itemStyle: { color: '#4299e1' } },
        { name: '下行', type: 'line', smooth: true, showSymbol: false, data: secs.map(p => p.down_bytes), lineStyle: { color: '#9f7aea' }, itemStyle: { color: '#9f7aea' } },
      ],
    }, true)
    const mins = (r.active_10m && r.active_10m.minutes) || []
    activeTotal.value = (r.active_10m && r.active_10m.total) || 0
    ac && ac.setOption({
      grid: { left: 24, right: 8, top: 8, bottom: 20 },
      xAxis: { type: 'category', data: mins.map(m => new Date(m.ts * 1000).toLocaleTimeString().slice(0, 5)), axisLabel: { fontSize: 9 } },
      yAxis: { type: 'value', show: false },
      series: [{ type: 'bar', data: mins.map(m => m.users), itemStyle: { color: '#4299e1' } }],
    }, true)
  } catch (e) { /* ignore realtime errors */ }
}
onMounted(() => {
  qc = echarts.init(qEl.value, 'dark'); bc = echarts.init(bEl.value, 'dark'); ac = echarts.init(aEl.value, 'dark')
  load(); timer = setInterval(load, 2000)
})
onBeforeUnmount(() => { clearInterval(timer);[qc, bc, ac].forEach(c => c && c.dispose()) })
watch(() => props.site, load)
</script>
