<template>
  <SiteNav active="logs" />
  <h2>访问明细 #{{ id }}</h2>
  <div class="card">
    <input v-model="f.status_min" placeholder="状态码≥" style="width:90px">
    <input v-model="f.take_min" placeholder="耗时≥ms" style="width:90px">
    <select v-model="f.spider">
      <option value="-1">全部</option><option value="0">人</option><option value="1">真蜘蛛</option>
      <option value="2">伪蜘蛛</option><option value="3">验证中</option>
    </select>
    <button @click="reload">查询</button>
  </div>
  <div class="card">
    <table><thead><tr><th>时间</th><th>IP</th><th>URI</th><th>状态</th><th>耗时ms</th><th>UA</th></tr></thead>
      <tbody><tr v-for="r in rows" :key="r.id">
        <td>{{ fmt(r.ts) }}</td><td>{{ r.ip }}</td><td>{{ r.uri }}</td><td>{{ r.status }}</td><td>{{ r.take_ms }}</td><td class="ua">{{ r.ua }}</td>
      </tr></tbody></table>
    <div v-if="!rows.length" class="empty">暂无数据</div>
    <button v-if="rows.length" @click="more">加载更多</button>
  </div>
</template>
<script setup>
import { ref, reactive, onMounted, inject } from 'vue'
import { useRoute } from 'vue-router'
import SiteNav from '../components/SiteNav.vue'
import { api, today } from '../api.js'
const id = useRoute().params.id
const rows = ref([]); const f = reactive({ status_min: '', take_min: '', spider: '-1' })
let cursorTS = 0, cursorID = 0
const showError = inject('showError')
function fmt(ts) { return new Date(ts * 1000).toLocaleString() }
function query() {
  const d = today()
  return api.logs(id, { start: d, end: d, status_min: f.status_min || 0, take_min: f.take_min || 0, spider: f.spider, cursor_ts: cursorTS, cursor_id: cursorID, limit: 50 })
}
async function reload() {
  try { cursorTS = 0; cursorID = 0; rows.value = (await query()).rows || [] }
  catch (e) { showError('加载失败：' + e.message) }
}
async function more() {
  const last = rows.value[rows.value.length - 1]; if (!last) return
  cursorTS = last.ts; cursorID = last.id
  try { rows.value = rows.value.concat((await query()).rows || []) }
  catch (e) { showError('加载失败：' + e.message) }
}
onMounted(reload)
</script>
<style scoped>.ua{max-width:280px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}</style>
