<template>
  <h2>总览</h2>
  <div v-if="banner" class="card" style="border-color:#e53e3e;color:#f6ad55">{{ banner }}</div>
  <div class="grid">
    <div v-for="s in sites" :key="s.id" class="card" @click="$router.push(`/site/${s.id}`)" style="cursor:pointer">
      <h3>{{ s.host }}</h3>
      <TrendChart :rows="s.trend" metric="requests" />
    </div>
    <div v-if="!sites.length" class="empty">暂无独立站点（在设置页升级待确认站点）</div>
  </div>
</template>
<script setup>
import { ref, onMounted, inject } from 'vue'
import { api, today } from '../api.js'
import TrendChart from '../components/TrendChart.vue'
const sites = ref([]); const banner = ref(''); const showError = inject('showError')
onMounted(async () => {
  try {
    const st = await api.systemStatus().catch(() => ({}))
    if (st && st.no_ingest) banner.value = '未收到日志，请检查 OpenResty syslog 配置与容器 IP'
    const r = await api.sites()
    const d = today()
    sites.value = await Promise.all((r.sites || []).map(async s => ({ ...s, trend: (await api.trend(s.id, d, d)).rows || [] })))
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
<style scoped>.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:16px}</style>
