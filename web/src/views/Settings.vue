<template>
  <h2>设置</h2>
  <div class="card"><h3>待确认站点</h3>
    <table><tbody><tr v-for="s in pending" :key="s.id">
      <td>{{ s.host }}</td>
      <td style="text-align:right"><button @click="promote(s.id)">升级</button> <button @click="ignore(s.id)" style="background:#4a5568">忽略</button></td>
    </tr></tbody></table>
    <div v-if="!pending.length" class="empty">暂无待确认站点</div>
  </div>
  <div class="card"><h3>别名归并</h3>
    <input v-model.number="alias.id" placeholder="站点 id" style="width:100px">
    并入 <input v-model.number="alias.target" placeholder="目标 id" style="width:100px">
    <button @click="doMerge">归并</button>
  </div>
  <div class="card"><h3>保留策略</h3>
    <label>明细天数 <input v-model.number="cfg.detail_days" style="width:80px"></label>
    <button @click="saveCfg">保存</button>
  </div>
  <div class="card"><h3>改密码</h3>
    <input v-model="oldp" type="password" placeholder="旧密码"> <input v-model="newp" type="password" placeholder="新密码">
    <button @click="chpw">修改</button> <span v-if="msg">{{ msg }}</span>
  </div>
  <div class="card"><h3>系统状态</h3><pre>{{ JSON.stringify(sys, null, 2) }}</pre></div>
</template>
<script setup>
import { ref, reactive, onMounted, inject } from 'vue'
import { api } from '../api.js'
const pending = ref([]); const cfg = ref({}); const sys = ref({})
const alias = reactive({ id: null, target: null })
const oldp = ref(''); const newp = ref(''); const msg = ref('')
const showError = inject('showError')
async function load() {
  try {
    pending.value = (await api.pending()).pending || []
    cfg.value = await api.getConfig()
    sys.value = await api.systemStatus()
  } catch (e) { showError('加载失败：' + e.message) }
}
async function promote(id) { try { await api.promote(id); load() } catch (e) { showError(e.message) } }
async function ignore(id) { try { await api.ignore(id); load() } catch (e) { showError(e.message) } }
async function doMerge() { try { await api.merge(alias.id, alias.target); load() } catch (e) { showError(e.message) } }
async function saveCfg() { try { await api.putConfig(cfg.value); msg.value = '' } catch (e) { showError(e.message) } }
async function chpw() { try { await api.changePassword(oldp.value, newp.value); msg.value = '已修改' } catch { msg.value = '失败' } }
onMounted(load)
</script>
