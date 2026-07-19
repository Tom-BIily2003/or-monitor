<!-- web/src/views/SiteDashboard.vue -->
<template>
  <div>
    <div class="site-nav">
      <n-button size="small" type="primary" tertiary disabled>概览</n-button>
      <n-button size="small" secondary @click="nav('/logs')">访问明细</n-button>
      <n-button size="small" secondary @click="nav('/errors')">错误与慢请求</n-button>
      <n-button size="small" secondary @click="nav('/spiders')">蜘蛛分析</n-button>
      <n-button size="small" secondary @click="nav('/visitors')">访客分析</n-button>
    </div>
    <n-grid :cols="6" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><MetricCard label="PV" :value="cur.pv" :prev="prev.pv" /></n-gi>
      <n-gi><MetricCard label="UV" :value="cur.uv" :prev="prev.uv" /></n-gi>
      <n-gi><MetricCard label="IP" :value="cur.ip" :prev="prev.ip" /></n-gi>
      <n-gi><MetricCard label="请求" :value="cur.requests" :prev="prev.requests" /></n-gi>
      <n-gi><MetricCard label="流量" :value="cur.bytes" :prev="prev.bytes" /></n-gi>
      <n-gi><MetricCard label="蜘蛛" :value="cur.spider" :prev="prev.spider" /></n-gi>
    </n-grid>
    <div style="margin-bottom:16px"><RealtimeMini :site="id" /></div>
    <div style="margin-bottom:16px"><TrendPanel :site="id" /></div>
    <n-grid :cols="2" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><n-card size="small" title="状态码"><StatusDonut :status="status" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top URI"><TopTable :items="topUri" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top IP"><TopTable :items="topIp" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top UA"><TopTable :items="topUa" /></n-card></n-gi>
      <n-gi><n-card size="small" title="Top Method"><TopTable :items="topMethod" /></n-card></n-gi>
    </n-grid>
  </div>
</template>
<script setup>
import { ref, watch, onMounted, inject } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import MetricCard from '../components/MetricCard.vue'
import TrendPanel from '../components/TrendPanel.vue'
import RealtimeMini from '../components/RealtimeMini.vue'
import StatusDonut from '../components/StatusDonut.vue'
import TopTable from '../components/TopTable.vue'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const route = useRoute()
const router = useRouter()
const state = useAppState()
const id = ref(route.params.id)
const cur = ref({}); const prev = ref({}); const status = ref({})
const topUri = ref([]); const topIp = ref([]); const topUa = ref([]); const topMethod = ref([])
const showError = inject('showError')
function nav(suffix) { router.push(`/site/${id.value}${suffix}`) }
async function load() {
  id.value = route.params.id
  try {
    cur.value = await api.summary(id.value, state.start, state.end)
    prev.value = await api.summary(id.value, shiftDateInt(state.start, -1), shiftDateInt(state.end, -1))
    status.value = await api.status(id.value, state.start, state.end)
    topUri.value = (await api.top(id.value, 'uri', state.start, state.end, 10)).items || []
    topIp.value = (await api.top(id.value, 'ip', state.start, state.end, 10)).items || []
    topUa.value = (await api.top(id.value, 'ua', state.start, state.end, 10)).items || []
    topMethod.value = (await api.top(id.value, 'method', state.start, state.end, 10)).items || []
  } catch (e) { showError && showError('加载失败：' + e.message) }
}
onMounted(load)
watch(() => [route.params.id, state.start, state.end], load)
</script>
<style scoped>
.site-nav { display:flex; gap:8px; flex-wrap:wrap; margin-bottom:16px; }
</style>
