<template>
  <div>
    <div ref="el" style="height:420px"></div>
    <div v-if="others.length" class="empty">未匹配到地图的地域：{{ others.map(o => o.name + '(' + o.count + ')').join('、') }}</div>
  </div>
</template>
<script setup>
import { ref, onMounted, watch } from 'vue'
import * as echarts from 'echarts'
import china from '../assets/china.json'
const props = defineProps({ regions: { type: Array, default: () => [] } })
const el = ref(null); const others = ref([]); let chart = null; let registered = false
function normProvince(name) {
  if (!name) return ''
  return name.replace(/(省|市|自治区|维吾尔|壮族|回族|特别行政区)/g, '')
}
function render() {
  if (!chart) return
  if (!registered) {
    for (const f of china.features) { f.properties.name = normProvince(f.properties.name) }
    echarts.registerMap('china', china)
    registered = true
  }
  const known = new Set(china.features.map(f => f.properties.name))
  const data = []; const other = []
  for (const r of props.regions) {
    const n = normProvince(r.name)
    if (n && known.has(n)) data.push({ name: n, value: r.count })
    else other.push({ name: r.name || '未知', count: r.count })
  }
  others.value = other
  const max = Math.max(1, ...data.map(d => d.value))
  chart.setOption({
    tooltip: { trigger: 'item' },
    visualMap: { min: 0, max, inRange: { color: ['#1a3a5a', '#4299e1', '#f6ad55'] }, textStyle: { color: '#ccc' } },
    series: [{ type: 'map', map: 'china', roam: true, data }],
  })
}
onMounted(() => { chart = echarts.init(el.value, 'dark'); render() })
watch(() => props.regions, render, { deep: true })
</script>
