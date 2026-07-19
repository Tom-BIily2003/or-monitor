<template>
  <n-config-provider :theme-overrides="themeOverrides">
    <n-message-provider>
      <n-layout has-sider style="min-height:100vh">
        <n-layout-sider bordered :width="200" content-style="padding:16px">
          <div style="font-weight:700;font-size:18px;margin-bottom:12px;color:#1677ff">or-monitor</div>
          <n-select v-model:value="siteSel" :options="siteOptions" size="small" @update:value="onSite" />
          <n-menu style="margin-top:12px" :value="menuKey" :options="menuOptions" @update:value="onMenu" />
        </n-layout-sider>
        <n-layout>
          <n-layout-header bordered style="padding:12px 24px;display:flex;gap:12px;align-items:center">
            <span style="color:#6b7280">时间范围</span>
            <n-select v-model:value="rangeSel" :options="rangeOptions" size="small" style="width:140px" @update:value="onRange" />
            <n-date-picker v-if="rangeSel === 'custom'" v-model:value="customRange" type="daterange" size="small" clearable @update:value="onCustom" />
            <n-button size="small" tertiary type="primary" style="margin-left:auto" @click="logout">退出登录</n-button>
          </n-layout-header>
          <n-layout-content content-style="padding:24px">
            <n-alert v-if="err" type="error" closable style="margin-bottom:16px" @close="err = ''">{{ err }}</n-alert>
            <router-view />
          </n-layout-content>
        </n-layout>
      </n-layout>
    </n-message-provider>
  </n-config-provider>
</template>

<script setup>
import { ref, provide, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, clearToken } from './api.js'
import { useAppState, setSite, setRange, dayInt } from './store.js'

// 宝塔风格浅色蓝主题
const themeOverrides = {
  common: {
    primaryColor: '#1677ff',
    primaryColorHover: '#4096ff',
    primaryColorPressed: '#0958d9',
    primaryColorSuppl: '#4096ff',
    bodyColor: '#f0f2f5',
    borderRadius: '8px',
  },
  Layout: { color: '#f0f2f5', headerColor: '#ffffff', siderColor: '#ffffff' },
}

const state = useAppState()
const router = useRouter()
const route = useRoute()
const err = ref('')
provide('showError', (m) => { err.value = m })

function logout() { clearToken(); router.push('/login') }

const siteSel = ref('all')
const siteOptions = ref([{ label: '全部站点', value: 'all' }])
const menuKey = ref('overview')
const menuOptions = [
  { label: '总览', key: 'overview' },
  { label: '设置', key: 'settings' },
]
const rangeSel = ref('today')
const rangeOptions = [
  { label: '今日', value: 'today' },
  { label: '昨日', value: 'yesterday' },
  { label: '近 7 天', value: '7d' },
  { label: '近 30 天', value: '30d' },
  { label: '自定义', value: 'custom' },
]
const customRange = ref(null)

function onSite(v) {
  setSite(v)
  router.push(v === 'all' ? '/' : `/site/${v}`)
}
function onMenu(k) {
  menuKey.value = k
  if (k === 'overview') { siteSel.value = 'all'; setSite('all'); router.push('/') }
  if (k === 'settings') router.push('/settings')
}
function onRange(v) {
  if (v === 'today') setRange(dayInt(0), dayInt(0))
  else if (v === 'yesterday') setRange(dayInt(-1), dayInt(-1))
  else if (v === '7d') setRange(dayInt(-6), dayInt(0))
  else if (v === '30d') setRange(dayInt(-29), dayInt(0))
}
function onCustom(ts) {
  if (!ts) return
  const toInt = (ms) => { const d = new Date(ms); return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate() }
  setRange(toInt(ts[0]), toInt(ts[1]))
}

let sitesLoaded = false
async function loadSites() {
  try {
    const r = await api.sites()
    siteOptions.value = [{ label: '全部站点', value: 'all' },
      ...(r.sites || []).map((s) => ({ label: s.host, value: String(s.id) }))]
    sitesLoaded = true
  } catch (e) { /* 未登录 401:留待登录后由下方 route watch 补拉 */ }
}

// 路由 → 下拉/菜单同步(前进后退、直接进 /site/:id) + 登录后补拉站点列表
watch(() => route.path, (p) => {
  if (p.startsWith('/site/')) { siteSel.value = route.params.id; menuKey.value = '' }
  else if (p === '/settings') menuKey.value = 'settings'
  else if (p === '/') { siteSel.value = 'all'; menuKey.value = 'overview' }
  if (p !== '/login' && !sitesLoaded) loadSites()
}, { immediate: true })
</script>

<style>
body{margin:0;font-family:system-ui;background:#f0f2f5;color:#1f2937}
.card{background:#fff;border:1px solid #e5e7eb;border-radius:8px;padding:16px;margin-bottom:16px}
table{width:100%;border-collapse:collapse}
th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #eef0f3}
th{color:#6b7280;font-weight:600}
button{background:#1677ff;color:#fff;border:0;border-radius:6px;padding:6px 12px;cursor:pointer}
button:hover{background:#4096ff}
input,select{background:#fff;border:1px solid #d0d5dd;color:#1f2937;border-radius:6px;padding:6px;margin-right:6px}
.empty{color:#9aa4b2;padding:24px;text-align:center}
.row{display:flex;gap:16px;flex-wrap:wrap}
h2,h3,h4{color:#1f2937}
</style>
