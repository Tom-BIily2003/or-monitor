<template>
  <h2>站点 #{{ id }}</h2>
  <div class="card"><h3>实时</h3><RealtimeChart :site="id" /></div>
  <div class="card"><h3>今日趋势（近 7 天分钟）</h3>
    <select v-model="metric"><option value="requests">Requests</option><option value="pv">PV</option><option value="uv">UV</option></select>
    <TrendChart :rows="trend" :metric="metric" />
  </div>
  <div class="row">
    <div class="card" style="flex:1;min-width:280px"><h3>状态码</h3><StatusDonut :status="status" /></div>
    <div class="card" style="flex:1;min-width:240px"><TopTable title="Top URI" :items="topUri" /></div>
    <div class="card" style="flex:1;min-width:240px"><TopTable title="Top IP" :items="topIp" /></div>
  </div>
  <nav class="tabs">
    <router-link :to="`/site/${id}/logs`">访问明细</router-link>
    <router-link :to="`/site/${id}/errors`">错误与慢请求</router-link>
    <router-link :to="`/site/${id}/spiders`">蜘蛛分析</router-link>
    <router-link :to="`/site/${id}/visitors`">访客分析</router-link>
  </nav>
</template>
<script setup>
import { ref, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import { api, today } from '../api.js'
import TrendChart from '../components/TrendChart.vue'
import StatusDonut from '../components/StatusDonut.vue'
import TopTable from '../components/TopTable.vue'
import RealtimeChart from '../components/RealtimeChart.vue'
const id = useRoute().params.id
const trend = ref([]); const status = ref({}); const topUri = ref([]); const topIp = ref([]); const metric = ref('requests')
const showError = inject('showError')
onMounted(async () => {
  try {
    const d = today()
    trend.value = (await api.trend(id, d, d)).rows || []
    status.value = await api.status(id, d, d)
    topUri.value = (await api.top(id, 'uri', d, d, 10)).items || []
    topIp.value = (await api.top(id, 'ip', d, d, 10)).items || []
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
<style scoped>.tabs{display:flex;gap:12px;margin-top:8px}.tabs a{color:#4299e1}</style>
