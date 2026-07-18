const TOKEN_KEY = 'or_token'
export function getToken() { return localStorage.getItem(TOKEN_KEY) || '' }
export function setToken(t) { localStorage.setItem(TOKEN_KEY, t) }
export function clearToken() { localStorage.removeItem(TOKEN_KEY) }

async function req(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) }
  const t = getToken()
  if (t) headers['Authorization'] = 'Bearer ' + t
  const res = await fetch('/api/v1' + path, { ...opts, headers })
  if (res.status === 401) { clearToken(); location.hash = '#/login'; throw new Error('unauthorized') }
  if (!res.ok) throw new Error('http ' + res.status)
  return res.json()
}

export const api = {
  login: (password) => req('/auth/login', { method: 'POST', body: JSON.stringify({ password }) }),
  changePassword: (o, n) => req('/auth/password', { method: 'POST', body: JSON.stringify({ Old: o, New: n }) }),
  sites: () => req('/sites'),
  pending: () => req('/sites/pending'),
  promote: (id) => req(`/sites/${id}/promote`, { method: 'POST' }),
  ignore: (id) => req(`/sites/${id}/ignore`, { method: 'POST' }),
  merge: (id, target) => req('/sites/merge', { method: 'POST', body: JSON.stringify({ ID: id, Target: target }) }),
  realtime: (site) => req(`/realtime?site=${site}`),
  trend: (site, s, e, gran) => req(`/stats/trend?site=${site}&start=${s}&end=${e}&granularity=${gran || 'minute'}`),
  summary: (site, s, e) => req(`/stats/summary?site=${site}&start=${s}&end=${e}`),
  sitesRank: (metric, s, e, order, limit) => req(`/sites/rank?metric=${metric}&start=${s}&end=${e}&order=${order || 'desc'}&limit=${limit || 0}`),
  uv: (site, s, e) => req(`/stats/uv?site=${site}&start=${s}&end=${e}`),
  top: (site, kind, s, e, limit) => req(`/stats/top?site=${site}&kind=${kind}&start=${s}&end=${e}&limit=${limit || 10}`),
  status: (site, s, e) => req(`/stats/status?site=${site}&start=${s}&end=${e}`),
  clients: (site, s, e) => req(`/stats/clients?site=${site}&start=${s}&end=${e}`),
  regions: (site, s, e) => req(`/stats/regions?site=${site}&start=${s}&end=${e}`),
  spiders: (site, s, e) => req(`/spiders?site=${site}&start=${s}&end=${e}`),
  logs: (site, q) => req(`/logs?site=${site}&` + new URLSearchParams(q).toString()),
  systemStatus: () => req('/system/status'),
  getConfig: () => req('/config'),
  putConfig: (c) => req('/config', { method: 'PUT', body: JSON.stringify(c) }),
}

export function today() {
  const d = new Date()
  return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
}
