<template>
  <div class="layout">
    <nav class="side">
      <router-link to="/">总览</router-link>
      <router-link to="/settings">设置</router-link>
    </nav>
    <main class="content">
      <div v-if="err" class="card" style="border-color:#e53e3e;color:#f6ad55">{{ err }} <button @click="err=''">×</button></div>
      <router-view />
    </main>
  </div>
</template>
<script setup>
import { ref, provide } from 'vue'
const err = ref('')
provide('showError', (m) => { err.value = m })
</script>
<style>
body{margin:0;font-family:system-ui;background:#0f1115;color:#e6e6e6}
.layout{display:flex;min-height:100vh}
.side{width:160px;background:#171a21;padding:16px;display:flex;flex-direction:column;gap:8px}
.side a{color:#9aa4b2;text-decoration:none;padding:8px;border-radius:6px}
.side a.router-link-active{background:#232833;color:#fff}
.content{flex:1;padding:24px;overflow:auto}
.card{background:#171a21;border:1px solid #232833;border-radius:8px;padding:16px;margin-bottom:16px}
table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #232833}
button{background:#2b6cb0;color:#fff;border:0;border-radius:6px;padding:6px 12px;cursor:pointer}
input,select{background:#0f1115;border:1px solid #232833;color:#e6e6e6;border-radius:6px;padding:6px;margin-right:6px}
.empty{color:#6b7280;padding:24px;text-align:center}
.row{display:flex;gap:16px;flex-wrap:wrap}
</style>
