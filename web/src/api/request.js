import axios from 'axios'
import { useExecutorStore } from '@/stores/executor'
import { ElMessageBox } from 'element-plus'

// Create axios instance
const request = axios.create({
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json'
  }
})

// Request interceptor
request.interceptors.request.use(
  (config) => {
    const executorStore = useExecutorStore()
    
    // Set base URL dynamically based on executor port
    if (executorStore.port) {
      config.baseURL = `http://127.0.0.1:${executorStore.port}`
    }
    
    // Add auth token
    if (executorStore.token) {
      config.headers['X-Executor-Token'] = executorStore.token
    }
    
    return config
  },
  (error) => {
    return Promise.reject(error)
  }
)

// Response interceptor
request.interceptors.response.use(
  (response) => {
    return response.data
  },
  (error) => {
    const respData = error.response?.data
    // Version end handling
    if (respData && respData.error === 'version_end') {
      const message = respData.message || '版本已停止维护'
      ElMessageBox.alert(message, '版本已停止维护', {
        dangerouslyUseHTMLString: true,
        confirmButtonText: '关闭',
        showClose: false,
        dangerouslyUseHTMLString: true,
      })
      // Reject with a specific error to allow callers to handle if needed
      return Promise.reject(new Error('version_end'))
    }

    console.error('API Error:', respData || error.message)
    return Promise.reject(error)
  }
)

export default request
