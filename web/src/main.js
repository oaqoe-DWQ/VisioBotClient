import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'
import zhCn from 'element-plus/dist/locale/zh-cn.mjs'
import en from 'element-plus/dist/locale/en.mjs'

import App from './App.vue'
import router from './router'
import './style.css'
import { useExecutorStore } from './stores/executor'
import i18n, { setLocale } from './i18n'

const app = createApp(App)

// Register Pinia first (needed for stores)
const pinia = createPinia()
app.use(pinia)

// Register i18n
app.use(i18n)

// Register Element Plus with i18n
const getElementLocale = () => {
  const saved = localStorage.getItem('locale')
  if (saved === 'en') return en
  if (saved === 'zh-CN') return zhCn
  
  // Check settings store
  try {
    const settings = localStorage.getItem('visiobot_settings')
    if (settings) {
      const parsed = JSON.parse(settings)
      if (parsed.language === 'en') return en
      if (parsed.language === 'cn') return zhCn
    }
  } catch (e) {
    // 忽略错误
  }
  
  // 检测系统语言
  try {
    const browserLang = navigator.language || navigator.userLanguage
    if (browserLang === 'en' || browserLang.startsWith('en-')) {
      return en
    }
    if (browserLang.startsWith('zh')) {
      return zhCn
    }
  } catch (e) {
    // 忽略错误
  }
  
  // 默认返回中文
  return zhCn
}

app.use(ElementPlus, {
  locale: getElementLocale()
})

// Register all Element Plus icons
for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component)
}

// Register Router
app.use(router)

// Executor integration: auto-connect in browser or Tauri mode
async function initExecutorIntegration() {
  const executorStore = useExecutorStore(pinia)
  const isTauri = typeof window !== 'undefined' && '__TAURI__' in window

  if (isTauri) {
    // Tauri mode: pull executor port/token from sidecar events/invoke
    try {
  const [{ listen }, { invoke }] = await Promise.all([
    import('@tauri-apps/api/event'),
    import('@tauri-apps/api/core')
  ])

  // Initial fetch
  try {
    const info = await invoke('get_executor_info')
    if (info?.port && info?.token) {
      executorStore.setConnection(info.port, info.token)
    }
  } catch (e) {
    console.warn('Failed to get executor info from Tauri:', e)
  }

  // Listen for updates from sidecar stdout parsing
  listen('executor_info', (event) => {
    const payload = event?.payload || {}
    const p = payload.port
    const t = payload.token
    if (p && t) {
      executorStore.setConnection(p, t)
    } else if (p) {
      executorStore.setConnection(p, executorStore.token || '')
    } else if (t) {
      executorStore.setConnection(executorStore.port || 0, t)
    }
  })
    } catch (e) {
      console.warn('Tauri APIs not available:', e)
    }
  } else {
    // Browser mode: try to reconnect using saved connection info first
    try {
      // Check if we have saved connection info in localStorage
      const saved = executorStore.port && executorStore.port > 0
      
      if (saved) {
        // Try to reconnect using saved connection info
        console.log('Attempting to reconnect using saved connection info:', { 
          port: executorStore.port, 
          token: executorStore.token ? executorStore.token.substring(0, 8) + '...' : 'empty' 
        })
        
        // Verify connection with saved info
        const ok = await executorStore.checkHealth()
        if (ok) {
          console.log('Successfully reconnected to executor using saved connection info')
          return
        } else {
          console.warn('Failed to reconnect with saved connection info, will try other methods')
        }
      }
      
      // Fallback: auto-connect using current page's port
      // When frontend and backend are bundled together, they run on the same port
      const currentPort = window.location.port || (window.location.protocol === 'https:' ? '443' : '80')
      const port = parseInt(currentPort, 10)
      
      if (port && port > 0) {
        // Try to get token from health endpoint
        const healthUrl = `${window.location.protocol}//${window.location.hostname}:${port}/api/v1/health`
        
        try {
          const response = await fetch(healthUrl)
          if (response.ok) {
            const data = await response.json()
            if (data.status === 'ok' && data.token) {
              // Auto-connect with port and token from health endpoint
              executorStore.setConnection(port, data.token)
              console.log('Auto-connected to executor:', { port, token: data.token.substring(0, 8) + '...' })
              
              // Verify connection
              await executorStore.checkHealth()
              return
            }
          }
        } catch (e) {
          console.warn('Failed to fetch health endpoint:', e)
        }
        
        // Fallback: try to connect with port only (token might be empty or set later)
        executorStore.setConnection(port, '')
      }
    } catch (e) {
      console.warn('Failed to auto-connect:', e)
    }
  }
}

initExecutorIntegration()

app.mount('#app')
