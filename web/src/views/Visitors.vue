<template>
  <SiteNav active="visitors" />
  <h2>访客分析 #{{ id }}</h2>
  <div class="row">
    <div class="card" style="flex:1;min-width:240px"><h4>设备（含蜘蛛/bot）</h4><div ref="devEl" style="height:220px"></div></div>
    <div class="card" style="flex:1;min-width:240px"><TopTable title="浏览器（含蜘蛛）" :items="browsers" /></div>
    <div class="card" style="flex:1;min-width:240px"><TopTable title="操作系统" :items="os" /></div>
  </div>
  <div class="card"><h3>地域分布</h3><GeoMap :regions="regions" /></div>
</template>
<script setup>
import { ref, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import * as echarts from 'echarts'
import { api, today } from '../api.js'
import TopTable from '../components/TopTable.vue'
import GeoMap from '../components/GeoMap.vue'
import SiteNav from '../components/SiteNav.vue'
const id = useRoute().params.id
const devEl = ref(null); const browsers = ref([]); const os = ref([]); const regions = ref([])
const showError = inject('showError')
const devName = { 0: 'PC', 1: '手机', 2: '平板', 3: '蜘蛛/Bot' }
onMounted(async () => {
  try {
    const d = today()
    const cd = await api.clients(id, d, d)
    browsers.value = cd.browsers || []
    os.value = cd.os || []
    regions.value = (await api.regions(id, d, d)).regions || []
    const devs = cd.devices || {}
    const chart = echarts.init(devEl.value, 'dark')
    chart.setOption({
      tooltip: { trigger: 'item' }, legend: { bottom: 0, textStyle: { color: '#ccc' } },
      series: [{ type: 'pie', radius: ['45%', '70%'], data: Object.keys(devs).map(k => ({ name: devName[k] || k, value: devs[k] })) }],
    })
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
