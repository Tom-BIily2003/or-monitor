import { createApp } from 'vue'
import naive from 'naive-ui'
import App from './App.vue'
import router from './router.js'
createApp(App).use(router).use(naive).mount('#app')
