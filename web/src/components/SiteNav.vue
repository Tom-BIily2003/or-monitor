<!-- web/src/components/SiteNav.vue: 单站页/子页共享的顶部子导航(概览返回 + 各功能区,当前区高亮) -->
<template>
  <div class="site-nav">
    <n-button
      v-for="t in tabs" :key="t.key" size="small"
      :type="active === t.key ? 'primary' : 'default'"
      :tertiary="active === t.key" :secondary="active !== t.key"
      @click="go(t.suffix)"
    >{{ t.label }}</n-button>
  </div>
</template>
<script setup>
import { useRoute, useRouter } from 'vue-router'
defineProps({ active: { type: String, required: true } })
const route = useRoute()
const router = useRouter()
const tabs = [
  { key: 'overview', label: '概览', suffix: '' },
  { key: 'logs', label: '访问明细', suffix: '/logs' },
  { key: 'errors', label: '错误与慢请求', suffix: '/errors' },
  { key: 'spiders', label: '蜘蛛分析', suffix: '/spiders' },
  { key: 'visitors', label: '访客分析', suffix: '/visitors' },
]
function go(suffix) { router.push(`/site/${route.params.id}${suffix}`) }
</script>
<style scoped>
.site-nav { display: flex; gap: 8px; flex-wrap: wrap; margin-bottom: 16px; }
</style>
