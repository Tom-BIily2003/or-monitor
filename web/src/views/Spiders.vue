<template>
  <SiteNav active="spiders" />
  <h2>蜘蛛分析 #{{ id }}</h2>
  <div class="row">
    <div class="card"><b>真蜘蛛</b><div style="font-size:24px">{{ realCnt }}</div></div>
    <div class="card"><b>验证中</b><div style="font-size:24px">{{ pendingCnt }}</div></div>
  </div>
  <div class="card">
    <h3>各引擎抓取量（仅已验证真蜘蛛）</h3>
    <div v-if="spiders.length" style="color:#9aa4b2;font-size:12px;margin-bottom:4px">点击柱子查看该蜘蛛的访问明细</div>
    <div ref="el" style="height:300px"></div>
    <div v-if="!spiders.length" class="empty">暂无数据</div>
  </div>
  <div v-if="picked" class="card">
    <h3 style="display:flex;align-items:center;gap:12px">
      {{ picked.name }} 的访问明细（今日,最多 50 条）
      <n-button size="tiny" secondary @click="picked = null">关闭</n-button>
    </h3>
    <table><thead><tr><th>时间</th><th>IP</th><th>URI</th><th>状态</th><th>耗时ms</th><th>UA</th></tr></thead>
      <tbody><tr v-for="r in spiderLogs" :key="r.id">
        <td>{{ fmt(r.ts) }}</td><td>{{ r.ip }}</td><td>{{ r.uri }}</td><td>{{ r.status }}</td><td>{{ r.take_ms }}</td><td class="ua">{{ r.ua }}</td>
      </tr></tbody></table>
    <div v-if="!spiderLogs.length" class="empty">该蜘蛛今日暂无明细</div>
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
const picked = ref(null); const spiderLogs = ref([])
let chart = null
const showError = inject('showError')
function fmt(ts) { return new Date(ts * 1000).toLocaleString() }
async function drill(sp) {
  if (!sp) return
  picked.value = sp
  try {
    const d = today()
    spiderLogs.value = (await api.logs(id, { start: d, end: d, spider_id: sp.id, limit: 50 })).rows || []
  } catch (e) { showError('加载失败：' + e.message) }
}
onMounted(async () => {
  try {
    const d = today()
    const r = await api.spiders(id, d, d)
    spiders.value = r.spiders || []
    const rows = (await api.trend(id, d, d)).rows || []
    realCnt.value = rows.reduce((a, x) => a + (x.spider_count || 0), 0)
    pendingCnt.value = rows.reduce((a, x) => a + (x.pending_count || 0), 0)
    if (spiders.value.length) {
      chart = echarts.init(el.value)
      chart.setOption({
        tooltip: {}, grid: { left: 60, right: 16, top: 16, bottom: 40 },
        xAxis: { type: 'category', data: spiders.value.map(s => s.name) },
        yAxis: { type: 'value' },
        series: [{ type: 'bar', data: spiders.value.map(s => s.count), itemStyle: { color: '#1677ff' } }],
      })
      chart.on('click', (p) => { if (p.componentType === 'series') drill(spiders.value[p.dataIndex]) })
    }
  } catch (e) { showError('加载失败：' + e.message) }
})
</script>
<style scoped>.ua{max-width:280px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}</style>
