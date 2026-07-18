<template>
  <div class="card" style="max-width:320px;margin:80px auto">
    <h2>or-monitor 登录</h2>
    <input v-model="pw" type="password" placeholder="密码" @keyup.enter="login" style="width:100%" />
    <p v-if="err" style="color:#e53e3e">{{ err }}</p>
    <button @click="login" style="margin-top:12px">登录</button>
  </div>
</template>
<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, setToken } from '../api.js'
const pw = ref(''); const err = ref(''); const router = useRouter()
async function login() {
  try { const r = await api.login(pw.value); setToken(r.token); router.push('/') }
  catch { err.value = '密码错误' }
}
</script>
