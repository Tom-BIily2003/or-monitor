<!-- web/src/views/OverviewAll.vue -->
<template>
  <div>
    <n-grid :cols="6" :x-gap="12" responsive="screen" style="margin-bottom:16px">
      <n-gi><MetricCard label="PV" :value="cur.pv" :prev="prev.pv" /></n-gi>
      <n-gi><MetricCard label="UV" :value="cur.uv" :prev="prev.uv" /></n-gi>
      <n-gi><MetricCard label="IP" :value="cur.ip" :prev="prev.ip" /></n-gi>
      <n-gi><MetricCard label="请求" :value="cur.requests" :prev="prev.requests" /></n-gi>
      <n-gi><MetricCard label="流量" :value="cur.bytes" :prev="prev.bytes" /></n-gi>
      <n-gi><MetricCard label="蜘蛛" :value="cur.spider" :prev="prev.spider" /></n-gi>
    </n-grid>
    <div style="margin-bottom:16px"><TrendPanel site="all" /></div>
    <SiteRankTable />
  </div>
</template>
<script setup>
import { ref, onMounted, watch, inject } from 'vue'
import MetricCard from '../components/MetricCard.vue'
import TrendPanel from '../components/TrendPanel.vue'
import SiteRankTable from '../components/SiteRankTable.vue'
import { api } from '../api.js'
import { useAppState, shiftDateInt } from '../store.js'
const state = useAppState()
const cur = ref({}); const prev = ref({})
const showError = inject('showError')
async function load() {
  try {
    cur.value = await api.summary('all', state.start, state.end)
    prev.value = await api.summary('all', shiftDateInt(state.start, -1), shiftDateInt(state.end, -1))
  } catch (e) { showError && showError('加载失败：' + e.message) }
}
onMounted(load)
watch(() => [state.start, state.end], load)
</script>
