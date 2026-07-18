import { reactive } from 'vue'

export function dayInt(offset = 0) {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
}

// site: 'all' | 数字 id;start/end: YYYYMMDD 整数。默认今日、全部站点。
const state = reactive({ site: 'all', start: dayInt(0), end: dayInt(0) })

export function useAppState() { return state }
export function setSite(s) { state.site = s }
export function setRange(s, e) { state.start = s; state.end = e }

// shiftDateInt 把 YYYYMMDD 整数按天数偏移(处理跨月/跨年)。
export function shiftDateInt(dateInt, days) {
  const y = Math.floor(dateInt / 10000)
  const m = Math.floor(dateInt / 100) % 100
  const d = dateInt % 100
  const dt = new Date(y, m - 1, d)
  dt.setDate(dt.getDate() + days)
  return dt.getFullYear() * 10000 + (dt.getMonth() + 1) * 100 + dt.getDate()
}
