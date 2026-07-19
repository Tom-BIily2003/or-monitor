<template>
  <SiteNav active="spiders" />
  <h2>蜘蛛分析 #{{ id }}</h2>
  <div class="row">
    <div class="card"><b>真蜘蛛</b><div style="font-size:24px">{{ realCnt }}</div></div>
    <div class="card"><b>验证中</b><div style="font-size:24px">{{ pendingCnt }}</div></div>
  </div>
  <div class="card"><h3>各引擎抓取量（仅已验证真蜘蛛）</h3><div ref="el" style="height:300px"></div>
    <div v-if="!spiders.length" class="empty">暂无数据</div>
  </div>
</template>
<script setup>
import { ref, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import * as echarts from 'echarts'
import { api, today } from '../api.js'
import SiteNav from '../components/SiteNav.vue'
const id = useRoute().params.id
const el = ref(null); const spiders = ref([]); const realCnt = ref(0); const pendingCnt = ref(0)
const showError = inject('showError')
onMounted(async () => {
  try {
    const d = today()
    const r = await api.spiders(id, d, d)
    spiders.value = r.spiders || []
    const rows = (await api.trend(id, d, d)).rows || []
    realCnt.value = rows.reduce((a, x) => a + (x.spider_count || 0), 0)
    pendingCnt.value = rows.reduce((a, x) => a + (x.pending_count || 0), 0)
    if (spiders.value.length) {
      const chart = echarts.init(el.value, 'dark')
      chart.setOption({
        tooltip: {}, grid: { left: 60, right: 16, top: 16, bottom: 40 },
        xAxis: { type: 'category', data: spiders.value.map(s => s.name) },
        yAxis: { type: 'value' },
        series: [{ type: 'bar', data: spiders.value.map(s => s.count), itemStyle: { color: '#4299e1' } }],
      })
    }
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
