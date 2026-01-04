<template>
  <el-card class="screen-card" shadow="hover">
    <template #header>
      <div class="card-header">
        <el-icon><Picture /></el-icon>
        <span>{{ t('app.deviceScreen') }}</span>
      </div>
    </template>
    <div 
      v-if="!device && !screenImage" 
      class="screen-container empty-screen-container"
      :style="screenContainerStyle"
    >
      <el-empty :description="t('app.selectDeviceToView')" :image-size="200" />
    </div>
    <div 
      v-else 
      class="screen-container"
      :style="screenContainerStyle"
    >
      <div class="screen-wrapper" :style="screenWrapperStyle">
        <!-- Loading state: show when device is selected but no images loaded yet -->
        <div v-if="isLoadingScreenshot && !screenImage" class="screenshot-loading">
          <el-icon class="loading-icon"><Loading /></el-icon>
          <span class="loading-text">加载中...</span>
        </div>
        
        <!-- Single image with preloading to prevent flickering -->
        <img
          v-if="screenImage"
          :src="screenImage"
          class="screen-image"
          alt="Device Screen"
          @error="handleStreamError"
          @load="handleImageLoad"
        />
      </div>
      <!-- Only show error when not loading and there's an actual error -->
      <div v-if="streamError && !isLoadingScreenshot && hasAnyImageLoaded" class="stream-error">
        <el-icon><Warning /></el-icon>
        <span>{{ t('app.streamError') }}</span>
      </div>
    </div>
  </el-card>
</template>

<script setup>
import { ref, computed, watch, nextTick, onUnmounted, onMounted } from 'vue'
import { Picture, Loading, Warning } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useExecutorStore } from '@/stores/executor'

const props = defineProps({
  device: {
    type: Object,
    default: null
  },
  deviceSerial: {
    type: String,
    default: ''
  },
  running: {
    type: Boolean,
    default: false
  }
})

const { t } = useI18n()
const executorStore = useExecutorStore()

// State
const screenImage = ref('')
const streamError = ref(false)
const isLoadingScreenshot = ref(false)
const isSensitiveScreen = ref(false)
let screenshotInterval = null
let consecutiveErrors = 0
const MAX_CONSECUTIVE_ERRORS = 5
let isUpdatingScreenshot = false
let currentAbortController = null

// Computed
const hasAnyImageLoaded = computed(() => !!screenImage.value)
const DEFAULT_DEVICE_WIDTH = 1080
const DEFAULT_DEVICE_HEIGHT = 1920

const deviceSize = computed(() => {
  if (props.device?.screen_size) {
    return {
      width: props.device.screen_size.width,
      height: props.device.screen_size.height
    }
  }
  return { width: DEFAULT_DEVICE_WIDTH, height: DEFAULT_DEVICE_HEIGHT }
})

const deviceAspectRatio = computed(() => deviceSize.value.width / deviceSize.value.height)

const screenContainerStyle = computed(() => ({
  aspectRatio: '1 / 2',
  width: '100%',
  height: 'auto',
  maxHeight: '100%',
  backgroundColor: '#fff'
}))

const screenWrapperStyle = computed(() => {
  const hasScreenshot = screenImage.value
  if (!props.device && !hasScreenshot) return {}
  
  const aspectRatio = props.device ? deviceAspectRatio.value : (DEFAULT_DEVICE_WIDTH / DEFAULT_DEVICE_HEIGHT)
  return {
    aspectRatio: `${aspectRatio}`,
    width: '100%',
    maxWidth: '100%',
    height: 'auto',
    maxHeight: '100%'
  }
})

// Methods
async function updateScreenshot() {
  const serial = props.deviceSerial || (props.device ? props.device.serial : null)
  if (!serial || !executorStore.connected || !executorStore.port) return

  // Check if device is online (if we have device info)
  if (props.device && props.device.status !== 'online') {
    if (screenshotInterval) {
      clearInterval(screenshotInterval)
      screenshotInterval = null
    }
    return
  }

  if (isUpdatingScreenshot) return

  // Throttle updates
  // ... (simplified logic, rely on interval)

  if (currentAbortController) currentAbortController.abort()
  currentAbortController = new AbortController()
  isUpdatingScreenshot = true

  const base = executorStore.baseUrl || `http://127.0.0.1:${executorStore.port}`
  let screenshotUrl = `${base}/api/v1/devices/${serial}/screenshot`
  
  const params = new URLSearchParams()
  if (executorStore.token) params.append('token', executorStore.token)
  params.append('t', Date.now().toString())
  const queryString = params.toString()
  if (queryString) screenshotUrl += `?${queryString}`
  
  try {
    const response = await fetch(screenshotUrl, {
      method: 'GET',
      headers: { 'Accept': 'image/png,image/*,*/*' },
      signal: currentAbortController.signal
    })
    
    const contentType = response.headers.get('content-type') || ''
    const sensitiveHeader = response.headers.get('X-Screenshot-Sensitive')
    const isSensitive = sensitiveHeader === 'true'
    
    if (!response.ok || !contentType.startsWith('image/')) {
      consecutiveErrors++
      if (consecutiveErrors >= 3 && hasAnyImageLoaded.value) {
        streamError.value = true
        isLoadingScreenshot.value = false
      }
      return
    }
    
    const blob = await response.blob()
    if (blob.size === 0 || !blob.type.startsWith('image/')) return

    if (isSensitive) {
      isSensitiveScreen.value = true
      if (screenImage.value) {
        isLoadingScreenshot.value = false
        consecutiveErrors = 0
        streamError.value = false
        return
      } else {
        isLoadingScreenshot.value = true
        consecutiveErrors = 0
        streamError.value = false
        return
      }
    }
    
    isSensitiveScreen.value = false
    const blobUrl = URL.createObjectURL(blob)
    
    const img = new Image()
    const oldUrl = screenImage.value
    
    img.onload = () => {
      screenImage.value = blobUrl
      if (oldUrl && oldUrl.startsWith('blob:')) {
        setTimeout(() => URL.revokeObjectURL(oldUrl), 100)
      }
      isLoadingScreenshot.value = false
      consecutiveErrors = 0
      streamError.value = false
    }
    
    img.onerror = () => {
      if (blobUrl && blobUrl.startsWith('blob:')) URL.revokeObjectURL(blobUrl)
      consecutiveErrors++
      if (consecutiveErrors >= 3) {
        if (hasAnyImageLoaded.value) streamError.value = true
        isLoadingScreenshot.value = false
      }
    }
    
    img.src = blobUrl
    if (!screenImage.value) isLoadingScreenshot.value = true
    
    consecutiveErrors = 0
    streamError.value = false
  } catch (error) {
    if (error.name !== 'AbortError') {
      consecutiveErrors++
      if (consecutiveErrors >= 3 && hasAnyImageLoaded.value) {
        streamError.value = true
        isLoadingScreenshot.value = false
      }
    }
  } finally {
    isUpdatingScreenshot = false
    currentAbortController = null
  }
}

function handleStreamError(event) {
  consecutiveErrors++
  if (consecutiveErrors >= 3 && hasAnyImageLoaded.value) {
    streamError.value = true
    isLoadingScreenshot.value = false
  }
}

function handleImageLoad() {
  if (isLoadingScreenshot.value) isLoadingScreenshot.value = false
  consecutiveErrors = 0
  streamError.value = false
}

function startPolling() {
  stopPolling()
  updateScreenshot()
  screenshotInterval = setInterval(() => {
    if (consecutiveErrors < MAX_CONSECUTIVE_ERRORS) {
      updateScreenshot()
    } else {
      stopPolling()
    }
  }, 300)
}

function stopPolling() {
  if (screenshotInterval) {
    clearInterval(screenshotInterval)
    screenshotInterval = null
  }
  if (currentAbortController) {
    currentAbortController.abort()
    currentAbortController = null
  }
  isUpdatingScreenshot = false
}

// Watchers
watch(() => props.running, (val) => {
  if (val) {
    startPolling()
  } else {
    stopPolling()
  }
}, { immediate: true })

watch(() => props.deviceSerial, (val) => {
  screenImage.value = '' // Clear image on device switch
  if (props.running && val) {
    startPolling()
  }
})

// Expose methods
defineExpose({
  setScreenshot: (base64) => {
    const base64Url = `data:image/png;base64,${base64}`
    screenImage.value = base64Url
    isLoadingScreenshot.value = false
    streamError.value = false
  }
})

// Lifecycle
onMounted(() => {
  if (props.running) startPolling()
})

onUnmounted(() => {
  stopPolling()
  if (screenImage.value && screenImage.value.startsWith('blob:')) {
    URL.revokeObjectURL(screenImage.value)
  }
})
</script>

<style scoped>
.card-header {
  display: flex;
  align-items: center;
  gap: 8px;
}

.screen-card {
  height: 100%;
  display: flex;
  flex-direction: column;
  max-height: 100vh;
  overflow: hidden;
  width: 100%; /* Changed from fixed 400px to 100% to fit parent */
}

.screen-card :deep(.el-card__body) {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 0;
  overflow: hidden;
  min-height: 0;
  max-height: 100%;
  width: 100%;
}

.empty-screen-container {
  display: flex;
  align-items: center;
  justify-content: center;
  background-color: #fff;
}

.empty-screen-container :deep(.el-empty) {
  padding: 20px;
}

.screen-container {
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
  background-color: #fff;
  overflow: hidden;
  min-height: 0;
  padding: 0;
  box-sizing: border-box;
  width: 100%;
  height: 100%;
}

.screen-wrapper {
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
  padding: 0;
  width: 100%;
  max-width: 100%;
  height: 100%;
  max-height: 100%;
  flex-shrink: 0;
}

.screen-image {
  width: 100%;
  height: 100%;
  object-fit: contain;
  display: block;
  image-rendering: -webkit-optimize-contrast;
  image-rendering: crisp-edges;
  margin: 0;
  min-width: 100%;
  min-height: 100%;
  backface-visibility: hidden;
  transform: translateZ(0);
}

.stream-error {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  color: #f56c6c;
  z-index: 10;
}

.screenshot-loading {
  position: absolute;
  top: 50%;
  left: 50%;
  transform: translate(-50%, -50%);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  color: #909399;
  z-index: 5;
}

.loading-icon {
  font-size: 32px;
  animation: rotating 2s linear infinite;
}

.loading-text {
  font-size: 14px;
  color: #909399;
}

@keyframes rotating {
  0% { transform: rotate(0deg); }
  100% { transform: rotate(360deg); }
}
</style>