import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { useSettingsStore } from '@/stores/settings'

// localStorage key for executor connection
const STORAGE_KEY = 'visiobot_executor_connection'

// Load connection info from localStorage
function loadConnectionFromStorage() {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (stored) {
      const data = JSON.parse(stored)
      return {
        port: data.port || 0,
        token: data.token || ''
      }
    }
  } catch (e) {
    console.warn('Failed to load executor connection from storage:', e)
  }
  return { port: 0, token: '' }
}

// Save connection info to localStorage
function saveConnectionToStorage(port, token) {
  try {
    const data = { port, token }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(data))
  } catch (e) {
    console.warn('Failed to save executor connection to storage:', e)
  }
}

// Clear connection info from localStorage
function clearConnectionFromStorage() {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch (e) {
    console.warn('Failed to clear executor connection from storage:', e)
  }
}

export const useExecutorStore = defineStore('executor', () => {
  // Load initial state from localStorage
  const saved = loadConnectionFromStorage()
  
  // State
  const port = ref(saved.port)
  const token = ref(saved.token)
  const connected = ref(false)
  const ws = ref(null)

  // Computed
  const baseUrl = computed(() => port.value ? `http://127.0.0.1:${port.value}` : '')
  const wsUrl = computed(() => port.value ? `ws://127.0.0.1:${port.value}` : '')

  // Actions
  function setConnection(p, t) {
    port.value = p
    token.value = t
    connected.value = true
    // Save to localStorage when connection is set
    if (p && p > 0) {
      saveConnectionToStorage(p, t || '')
    }
  }

  function disconnect() {
    if (ws.value && ws.value.close) {
      ws.value.close()
      ws.value = null
    }
    // Keep port and token in state and localStorage for reconnection
    // Only mark as disconnected
    connected.value = false
    // Note: We keep the connection info in localStorage so user can reconnect easily
  }
  
  // Function to completely clear connection (including localStorage)
  function clearConnection() {
    if (ws.value && ws.value.close) {
      ws.value.close()
      ws.value = null
    }
    port.value = 0
    token.value = ''
    connected.value = false
    // Clear from localStorage
    clearConnectionFromStorage()
  }

  async function checkHealth() {
    if (!port.value) return false
    try {
      const response = await fetch(`${baseUrl.value}/api/v1/health`)
      const data = await response.json()
      connected.value = data.status === 'ok'

      // Update version in settings store if provided by backend
      if (data.version) {
        try {
          const settingsStore = useSettingsStore()
          settingsStore.setVersion(data.version)
        } catch (e) {
          console.warn('Failed to update version from health response:', e)
        }
      }
      
      // Update token if provided in health response (for auto-connect)
      if (data.token && data.token !== token.value) {
        token.value = data.token
        // Save updated token to localStorage
        if (port.value && port.value > 0) {
          saveConnectionToStorage(port.value, data.token)
        }
      }
      
      // If connection is successful and we have port/token, ensure they're saved
      if (connected.value && port.value && port.value > 0) {
        saveConnectionToStorage(port.value, token.value || '')
      }
      
      return connected.value
    } catch {
      connected.value = false
      return false
    }
  }

  // Create a resilient WebSocket connection with auto-reconnect and heartbeat
  function connectTaskWebSocket(taskId, onMessage) {
    if (!port.value || !token.value) return null

    let socket = null
    let manuallyClosed = false
    let reconnectAttempts = 0
    let heartbeatTimer = null
    let reconnectTimer = null

    const maxReconnectAttempts = 5

    const stopHeartbeat = () => {
      if (heartbeatTimer) {
        clearInterval(heartbeatTimer)
        heartbeatTimer = null
      }
    }

    const startHeartbeat = () => {
      stopHeartbeat()
      heartbeatTimer = setInterval(() => {
        try {
          if (socket && socket.readyState === WebSocket.OPEN) {
            socket.send(JSON.stringify({ type: 'ping', ts: Date.now() }))
          }
        } catch (e) {
          console.error('WebSocket heartbeat error:', e)
        }
      }, 15000)
    }

    const cleanupReconnect = () => {
      if (reconnectTimer) {
        clearTimeout(reconnectTimer)
        reconnectTimer = null
      }
    }

    const connect = () => {
      cleanupReconnect()

      const url = `${wsUrl.value}/ws/v1/tasks/${taskId}/events?token=${token.value}`
      socket = new WebSocket(url)
      ws.value = socket

      socket.onopen = () => {
        reconnectAttempts = 0
        startHeartbeat()
      }

      socket.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data)
          if (onMessage) onMessage(data)
        } catch (e) {
          console.error('Failed to parse WebSocket message:', e)
        }
      }

      socket.onerror = (error) => {
        console.error('WebSocket error:', error)
      }

      socket.onclose = () => {
        stopHeartbeat()
        if (manuallyClosed) {
          return
        }
        if (reconnectAttempts >= maxReconnectAttempts) {
          console.warn('Max WebSocket reconnect attempts reached')
          return
        }
        const delay = Math.min(30000, 1000 * Math.pow(2, reconnectAttempts))
        reconnectAttempts += 1
        reconnectTimer = setTimeout(() => {
          console.info('Reconnecting WebSocket...', reconnectAttempts)
          connect()
        }, delay)
      }
    }

    // Start initial connection
    connect()

    // Return a small controller with close() to allow callers to stop auto-reconnect
    return {
      close() {
        manuallyClosed = true
        stopHeartbeat()
        cleanupReconnect()
        if (socket && socket.readyState === WebSocket.OPEN) {
          socket.close()
        }
        socket = null
      }
    }
  }

  return {
    port,
    token,
    connected,
    baseUrl,
    wsUrl,
    ws, // Expose WebSocket connection
    setConnection,
    disconnect,
    clearConnection,
    checkHealth,
    connectTaskWebSocket
  }
})
