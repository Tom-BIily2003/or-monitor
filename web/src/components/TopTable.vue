<template>
  <div>
    <h4 v-if="title">{{ title }}</h4>
    <table><tbody>
      <tr v-for="(it, i) in items" :key="i"><td>{{ it.value }}</td><td style="text-align:right">{{ it.count }}</td></tr>
    </tbody></table>
    <div v-if="!items || !items.length" class="empty">暂无数据</div>
  </div>
</template>
<script setup>
defineProps({ title: String, items: { type: Array, default: () => [] } })
</script>
