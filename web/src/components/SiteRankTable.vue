<!-- web/src/components/SiteRankTable.vue -->
<template>
  <n-card size="small" title="站点排行榜">
    <n-data-table :columns="columns" :data="rows" :row-props="rowProps" size="small" />
  </n-card>
</template>
<script setup>
import { ref, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'
import { useAppState } from '../store.js'
const state = useAppState(); const router = useRouter()
const rows = ref([])
const numCol = (title, key) => ({ title, key, sorter: (a, b) => a[key] - b[key] })
const columns = [
  { title: '域名', key: 'host' },
  numCol('PV', 'pv'), numCol('UV', 'uv'), numCol('IP', 'ip'),
  numCol('请求', 'requests'), numCol('流量', 'bytes'), numCol('蜘蛛', 'spider'),
]
function rowProps(row) {
  return { style: 'cursor:pointer', onClick: () => router.push(`/site/${row.id}`) }
}
async function load() {
  try {
    const r = await api.sitesRank('pv', state.start, state.end, 'desc', 0)
    rows.value = r.sites || []
  } catch (e) { /* ignore */ }
}
onMounted(load)
watch(() => [state.start, state.end], load)
</script>
