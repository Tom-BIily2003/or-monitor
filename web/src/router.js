import { createRouter, createWebHashHistory } from 'vue-router'
import { getToken } from './api.js'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue') },
  { path: '/', component: () => import('./views/OverviewAll.vue') },
  { path: '/site/:id', component: () => import('./views/SiteDashboard.vue') },
  { path: '/site/:id/logs', component: () => import('./views/Logs.vue') },
  { path: '/site/:id/errors', component: () => import('./views/Errors.vue') },
  { path: '/site/:id/spiders', component: () => import('./views/Spiders.vue') },
  { path: '/site/:id/visitors', component: () => import('./views/Visitors.vue') },
  { path: '/settings', component: () => import('./views/Settings.vue') },
]

const router = createRouter({ history: createWebHashHistory(), routes })
router.beforeEach((to) => {
  if (to.path !== '/login' && !getToken()) return '/login'
})
export default router
