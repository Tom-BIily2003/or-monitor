<template>
  <SiteNav active="errors" />
  <h2>错误与慢请求 #{{ id }}</h2>
  <div class="card"><h3>4xx / 5xx 趋势</h3>
    <select v-model="metric"><option value="s4xx">4xx</option><option value="s5xx">5xx</option></select>
    <TrendChart :rows="trend" :metric="metric" />
  </div>
  <div class="row">
    <div class="card" style="flex:1;min-width:320px"><h3>错误请求（状态≥400）</h3>
      <table><thead><tr><th>时间</th><th>IP</th><th>URI</th><th>状态</th></tr></thead>
        <tbody><tr v-for="r in errs" :key="r.id"><td>{{ fmt(r.ts) }}</td><td>{{ r.ip }}</td><td>{{ r.uri }}</td><td>{{ r.status }}</td></tr></tbody></table>
      <div v-if="!errs.length" class="empty">暂无数据</div>
    </div>
    <div class="card" style="flex:1;min-width:320px"><h3>慢请求（≥1000ms）</h3>
      <table><thead><tr><th>时间</th><th>URI</th><th>耗时ms</th></tr></thead>
        <tbody><tr v-for="r in slow" :key="r.id"><td>{{ fmt(r.ts) }}</td><td>{{ r.uri }}</td><td>{{ r.take_ms }}</td></tr></tbody></table>
      <div v-if="!slow.length" class="empty">暂无数据</div>
    </div>
  </div>
</template>
<script setup>
import { ref, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import SiteNav from '../components/SiteNav.vue'
import { api, today } from '../api.js'
import TrendChart from '../components/TrendChart.vue'
const id = useRoute().params.id
const trend = ref([]); const errs = ref([]); const slow = ref([]); const metric = ref('s4xx')
const showError = inject('showError')
function fmt(ts) { return new Date(ts * 1000).toLocaleString() }
onMounted(async () => {
  try {
    const d = today()
    trend.value = (await api.trend(id, d, d)).rows || []
    errs.value = (await api.logs(id, { start: d, end: d, status_min: 400, spider: -1, limit: 50 })).rows || []
    slow.value = (await api.logs(id, { start: d, end: d, take_min: 1000, spider: -1, limit: 50 })).rows || []
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
