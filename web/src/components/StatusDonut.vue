<template><div ref="el" style="height:240px"></div></template>
<script setup>
import { ref, onMounted, watch } from 'vue'
import * as echarts from 'echarts'
const props = defineProps({ status: { type: Object, default: () => ({}) } })
const el = ref(null); let chart = null
function render() {
  if (!chart) return
  const s = props.status || {}
  chart.setOption({
    tooltip: { trigger: 'item' },
    legend: { bottom: 0, textStyle: { color: '#ccc' } },
    series: [{
      type: 'pie', radius: ['45%', '70%'],
      data: [
        { name: '2xx', value: s.s2xx || 0 },
        { name: '3xx', value: s.s3xx || 0 },
        { name: '4xx', value: s.s4xx || 0 },
        { name: '5xx', value: s.s5xx || 0 },
      ],
    }],
  })
}
onMounted(() => { chart = echarts.init(el.value, 'dark'); render() })
watch(() => props.status, render, { deep: true })
</script>
