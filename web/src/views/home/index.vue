<template>
  <div class="home-container">
    <div class="home-layout">
      <!-- Left Panel: Chat style with default system message -->
      <div class="left-panel chat-panel">
        <div 
          ref="messagesContainer"
          class="chat-messages"
          @scroll="handleScroll"
        >
          <div 
            v-for="message in messages" 
            :key="message.id" 
            class="chat-message"
            :class="{ 'message-user': message.role === 'user', 'message-assistant': message.role === 'assistant' }"
          >
            <div v-if="message.role === 'assistant'" class="avatar">A</div>
            <div class="bubble" :class="{ 'bubble-user': message.role === 'user', 'bubble-assistant': message.role === 'assistant' }">
              <!-- Main message content -->
              <div class="message-content" style="white-space: pre-line;">
                {{ message.content }}
              </div>
              <!-- Thinking section (collapsible) - only for assistant messages with stepIndex -->
              <div v-if="message.role === 'assistant' && message.stepIndex !== undefined" class="thinking-section">
                <div 
                  class="thinking-header"
                  @click="message.showThinking = !message.showThinking"
                >
                  <el-icon class="thinking-icon" :class="{ 'expanded': message.showThinking }">
                    <ArrowRight />
                  </el-icon>
                  <span class="thinking-label">🧠 AI思考</span>
                  <span v-if="message.thinkingList && message.thinkingList.length" class="thinking-indicator">（{{ message.thinkingList.length }}次调用）</span>
                </div>
                <div 
                  v-show="message.showThinking" 
                  class="thinking-content"
                >
                  <template v-if="message.thinkingList && message.thinkingList.length">
                    <div 
                      v-for="(entry, idx) in message.thinkingList" 
                      :key="idx" 
                      class="thinking-entry"
                      :class="{ 'action-entry': entry.isAction }"
                    >
                      <div class="thinking-entry-header">
                        <span v-if="entry.isAction" class="entry-number action-label">🔧 执行动作</span>
                        <span v-else class="entry-number">🧠 思考 {{ getThinkingIndex(message.thinkingList, idx) }}</span>
                        <el-tag v-if="entry.done" size="small" :type="entry.isAction ? 'info' : 'success'">完成</el-tag>
                        <el-tag v-else size="small" type="warning">思考中...</el-tag>
                      </div>
                      <div class="thinking-entry-content" style="white-space: pre-line;">
                        {{ entry.content || '等待响应...' }}
                      </div>
                    </div>
                  </template>
                  <div v-else class="thinking-placeholder">
                    等待AI思考...
                  </div>
                </div>
              </div>
            </div>
            <div v-if="message.role === 'user'" class="avatar avatar-user">U</div>
          </div>
        </div>

        <div class="chat-composer">
          <div class="chat-input-shell">
            <el-input
              v-model="quickForm.prompt"
              type="textarea"
              :autosize="{ minRows: 3, maxRows: 5 }"
              :placeholder="t('app.enterAutomationTask')"
              resize="none"
              class="chat-textarea"
            />
            <div class="chat-composer-footer">
            <el-dropdown 
              trigger="click" 
              class="pill-dropdown"
              @command="handleModelSelect"
            >
              <el-button class="pill-button" round>
                <span class="pill-button-text">
                  {{ selectedModelName || t('app.selectModelPlaceholder') }}
                </span>
                <el-icon><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item 
                    v-for="model in models" 
                    :key="model.id" 
                    :command="model.id"
                  >
                    {{ model.name }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>

            <el-dropdown 
              trigger="click" 
              class="pill-dropdown"
              @command="handleDeviceSelect"
            >
              <el-button class="pill-button" round>
                <span class="pill-button-text">
                  {{ selectedDeviceLabel || t('app.selectDevicePlaceholder') }}
                </span>
                <el-icon><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item 
                    v-for="device in devices" 
                    :key="device.serial" 
                    :command="device.serial"
                    :disabled="device.status !== 'online'"
                  >
                    <span :class="{ 'device-offline': device.status !== 'online' }">
                      {{ device.name || device.serial }}（{{ device.serial }}）
                      <span v-if="device.status !== 'online'" class="offline-badge">离线</span>
                    </span>
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>

              <el-button 
                v-if="!isTaskRunning"
                type="primary" 
                circle
                :icon="Promotion"
                :disabled="!executorStore.connected || !quickForm.modelId || !quickForm.prompt.trim() || !selectedDeviceSerial"
                :loading="creating"
                @click="handleCreateTask"
                class="send-btn"
              />
              <el-button 
                v-else
                type="danger" 
                circle
                :icon="VideoPause"
                :disabled="!currentTaskID"
                @click="handleStopTask"
                class="stop-btn"
              >
                停止
              </el-button>
            </div>
          </div>
        </div>
      </div>

      <!-- Right Panel: Device Screen -->
      <div class="right-panel">
        <DeviceScreen 
          ref="deviceScreenRef"
          :device="selectedDevice"
          :device-serial="selectedDeviceSerial"
          :running="!!selectedDeviceSerial"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref, onMounted, onUnmounted, watch, nextTick, computed } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Promotion, ArrowDown, ArrowRight, VideoPause } from '@element-plus/icons-vue'
import { useExecutorStore } from '@/stores/executor'
import { useI18n } from 'vue-i18n'
import { listModels, getDefaultModel } from '@/api/model'
import { listDevices } from '@/api/device'
import DeviceScreen from '@/components/DeviceScreen.vue'

const router = useRouter()
const executorStore = useExecutorStore()
const { t } = useI18n()

const models = ref([])
const loadingModels = ref(false)
const creating = ref(false)
const devices = ref([])
const loadingDevices = ref(false)
const selectedDeviceSerial = ref(null)
const selectedDevice = ref(null)
const deviceScreenRef = ref(null)

const messages = ref([
  {
    id: 1,
    role: 'assistant',
    content: t('app.assistantGreeting')
  }
])

// Smart scroll state
const messagesContainer = ref(null)
const shouldAutoScroll = ref(true) // Whether to auto-scroll to bottom
const isUserScrolling = ref(false) // Whether user is manually scrolling
let scrollTimeout = null // Timeout to detect when user stops scrolling

const deviceForm = reactive({
  serial: null
})

const quickForm = reactive({
  modelId: null,
  prompt: ''
})

const selectedModelName = computed(() => {
  const found = models.value.find(m => m.id === quickForm.modelId)
  return found ? found.name : ''
})

const selectedDeviceLabel = computed(() => {
  const found = devices.value.find(d => d.serial === selectedDeviceSerial.value)
  if (!found) return ''
  const name = found.name || found.serial
  return name === found.serial ? name : `${name} (${found.serial})`
})

// Computed to check if any image has been loaded
const hasAnyImageLoaded = computed(() => {
  return !!screenImage.value
})

// Default device size (9:16 aspect ratio - common phone size)
const DEFAULT_DEVICE_WIDTH = 1080
const DEFAULT_DEVICE_HEIGHT = 1920 // 9:16 ratio (1080/1920 = 0.5625)

// Get thinking index (excluding action entries)
function getThinkingIndex(list, idx) {
  let count = 0
  for (let i = 0; i <= idx; i++) {
    if (!list[i].isAction) count++
  }
  return count
}

// Format action description for display
function formatActionDescription(action, params) {
  if (!action) return '未知操作'
  
  const p = params || {}
  switch (action.toLowerCase()) {
    case 'tap':
    case 'click':
      if (p.text) return `点击文本「${p.text}」`
      if (p.x !== undefined && p.y !== undefined) return `点击坐标 (${Math.round(p.x)}, ${Math.round(p.y)})`
      return '点击操作'
    case 'double_tap':
    case 'doubleclick':
      if (p.x !== undefined && p.y !== undefined) return `双击坐标 (${Math.round(p.x)}, ${Math.round(p.y)})`
      return '双击操作'
    case 'long_press':
    case 'longpress':
      if (p.x !== undefined && p.y !== undefined) return `长按坐标 (${Math.round(p.x)}, ${Math.round(p.y)})`
      return '长按操作'
    case 'swipe':
      if (p.startX !== undefined && p.startY !== undefined && p.endX !== undefined && p.endY !== undefined) {
        return `滑动: (${Math.round(p.startX)}, ${Math.round(p.startY)}) → (${Math.round(p.endX)}, ${Math.round(p.endY)})`
      }
      if (p.direction) return `向${p.direction}滑动`
      return '滑动操作'
    case 'scroll':
      if (p.direction) return `向${p.direction}滚动`
      return '滚动操作'
    case 'input':
    case 'type':
    case 'input_text':
      if (p.text) return `输入文本「${p.text}」`
      return '输入操作'
    case 'back':
      return '返回上一页'
    case 'home':
      return '返回主屏幕'
    case 'screenshot':
      return '截取屏幕'
    case 'wait':
      if (p.duration || p.ms) return `等待 ${p.duration || p.ms}ms`
      return '等待'
    case 'done':
    case 'finish':
      return '任务完成'
    case 'open_app':
    case 'launch':
      if (p.app_name || p.package) return `打开应用「${p.app_name || p.package}」`
      return '打开应用'
    case 'close_app':
      return '关闭应用'
    case 'exit_app':
    case 'force_stop':
      if (p.package) return `退出应用「${p.package}」`
      return '退出应用'
    default:
      return action
  }
}

async function loadModels() {
  loadingModels.value = true
  try {
    const res = await listModels()
    models.value = res.models || []
    
    // Try to load default model
    try {
      const defaultRes = await getDefaultModel()
      if (defaultRes.model && defaultRes.model.id) {
        quickForm.modelId = defaultRes.model.id
      } else if (models.value.length > 0) {
        quickForm.modelId = models.value[0].id
      }
    } catch (e) {
      if (models.value.length > 0) {
        quickForm.modelId = models.value[0].id
      }
    }
  } catch (e) {
    console.error('Failed to load models:', e)
    ElMessage.error(t('app.loadModelsFailed'))
  } finally {
    loadingModels.value = false
  }
}

async function loadDevices() {
  loadingDevices.value = true
  try {
    const res = await listDevices()
    // Show all devices (including offline ones), but only allow selecting online ones
    devices.value = res.devices || []
  } catch (e) {
    console.error('Failed to load devices:', e)
    ElMessage.error(t('app.loadDevicesFailed'))
  } finally {
    loadingDevices.value = false
  }
}

async function handleDeviceChange(serial) {
  if (!serial) {
    selectedDevice.value = null
    return
  }

  // Find device by serial
  const device = devices.value.find(d => d.serial === serial)
  if (!device) {
    ElMessage.warning(t('app.deviceNotFound'))
    selectedDeviceSerial.value = null
    return
  }

  if (!executorStore.connected || !executorStore.port) {
    ElMessage.warning(t('app.executorNotConnected'))
    selectedDeviceSerial.value = null
    return
  }

  // Check if device is actually connected (has driver)
  if (device.status !== 'online') {
    ElMessage.warning(t('app.deviceNotOnline'))
    selectedDeviceSerial.value = null
    return
  }

  selectedDevice.value = device
  
  console.log('Device selected:', {
    serial,
    port: executorStore.port,
    hasToken: !!executorStore.token,
    baseUrl: executorStore.baseUrl
  })
}

let wsConnection = null
let currentTaskID = null
const isTaskRunning = ref(false)
const planSteps = ref([]) // Store planned steps

async function handleCreateTask() {
  if (!quickForm.modelId || !quickForm.prompt.trim()) {
    ElMessage.warning(t('app.fillModelAndPrompt'))
    return
  }
  
  if (!executorStore.connected) {
    ElMessage.warning(t('app.executorNotConnected'))
    return
  }

  if (!selectedDeviceSerial.value) {
    ElMessage.warning(t('app.selectDevice'))
    return
  }
  
  // Ensure selectedDevice is set
  if (!selectedDevice.value) {
    const device = devices.value.find(d => d.serial === selectedDeviceSerial.value)
    if (device) {
      selectedDevice.value = device
    }
  }
  
  creating.value = true
  try {
    const { runUIAgent } = await import('@/api/uiagent')
    const { useSettingsStore } = await import('@/stores/settings')
    const settingsStore = useSettingsStore()

    const lang = settingsStore.language === 'en' ? 'en' : 'zh'
    // Get selected model's reasoning_effort
    const selectedModel = models.value.find(m => m.id === quickForm.modelId)
    const reasoningEffort = selectedModel?.reasoning_effort || ''

    const response = await runUIAgent({
      task: quickForm.prompt,
      device_id: selectedDeviceSerial.value,
      model_id: quickForm.modelId,
      max_steps: settingsStore.maxSteps,
      lang,
      use_mcp: settingsStore.useMcp,
      stream: settingsStore.stream,
      runner_type: settingsStore.runnerType,
      reasoning_effort: reasoningEffort,
    })

    // Add user message
    messages.value.push({
      id: Date.now(),
      role: 'user',
      content: quickForm.prompt
    })

    // Store task ID and connect to WebSocket
    currentTaskID = response.task_id
    isTaskRunning.value = true
    connectWebSocket(response.task_id)

    // Clear input
    quickForm.prompt = ''

    ElMessage.success('任务已启动，正在实时更新...')
  } catch (e) {
    console.error('Failed to run UI agent:', e)
    ElMessage.error(e.message || t('app.createTaskFailed'))
  } finally {
    creating.value = false
  }
}

function connectWebSocket(taskID) {
  // Close existing connection
  if (wsConnection) {
    wsConnection.close()
  }

  const base = executorStore.baseUrl || `http://127.0.0.1:${executorStore.port}`
  const wsProtocol = base.startsWith('https') ? 'wss' : 'ws'
  const wsBase = base.replace(/^https?:\/\//, '')
  let wsUrl = `${wsProtocol}://${wsBase}/ws/v1/tasks/${taskID}/events`
  
  if (executorStore.token) {
    wsUrl += `?token=${encodeURIComponent(executorStore.token)}`
  }

  wsConnection = new WebSocket(wsUrl)

  wsConnection.onopen = () => {
    console.log('WebSocket connected for task:', taskID)
  }

  wsConnection.onmessage = (event) => {
    try {
      const data = JSON.parse(event.data)
      handleWebSocketEvent(data)
    } catch (e) {
      console.error('Failed to parse WebSocket message:', e)
    }
  }

  wsConnection.onerror = (error) => {
    console.error('WebSocket error:', error)
  }

  wsConnection.onclose = () => {
    console.log('WebSocket closed')
  }
}

function handleWebSocketEvent(event) {
  console.log('[WS Event]', event.type, event.payload) // Debug log
  
  switch (event.type) {
    case 'task_start':
      // Store planned steps (may be empty if planning happens later)
      if (event.payload.plan_steps && event.payload.plan_steps.length > 0) {
        planSteps.value = event.payload.plan_steps
        console.log('[task_start] Received plan_steps:', planSteps.value.length)
      }
      
      // Only show task started message, plan will be shown by task_plan_ready
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: '任务开始执行，正在解析任务步骤...'
      })
      isTaskRunning.value = true
      break

    case 'task_plan_ready':
      // Store planned steps when plan is ready
      planSteps.value = event.payload.plan_steps || []
      console.log('[task_plan_ready] Received plan_steps:', planSteps.value.length, planSteps.value)
      
      // Show plan message
      if (planSteps.value.length > 0) {
        const planMessage = `📋 任务计划已生成（共 ${planSteps.value.length} 步）：\n${planSteps.value.map((s, i) => `${i + 1}. ${s}`).join('\n')}`
        messages.value.push({
          id: Date.now(),
          role: 'assistant',
          content: planMessage
        })
      }
      break

    case 'step_start':
      // Determine step name based on whether it exceeds planned steps
      let stepName = ''
      const stepIndex = event.payload.step_index
      const isWithinPlan = stepIndex < planSteps.value.length
      console.log('[step_start] stepIndex:', stepIndex, 'planSteps.length:', planSteps.value.length, 'isWithinPlan:', isWithinPlan)
      
      if (isWithinPlan) {
        // Within planned steps - show as planned
        stepName = `步骤 ${stepIndex + 1}：${planSteps.value[stepIndex]}`
      } else {
        // Exceeds planned steps
        stepName = `步骤 ${stepIndex + 1}（超出计划）`
        if (event.payload.step_content) {
          stepName += `：${event.payload.step_content}`
        } else if (event.payload.action_name) {
          stepName += `：${event.payload.action_name}`
        }
      }
      
      const planStatus = isWithinPlan ? '按计划执行' : '超出计划'
      let stepContent = `开始执行${stepName}\n状态：${planStatus}`
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: stepContent,
        stepIndex: event.payload.step_index, // Store step index for thinking association
        thinking: '', // Initialize as empty string, will be updated by thinking event
        showThinking: false // Default to collapsed
      })
      break

    case 'screenshot':
      // Update device screen with new screenshot (from WebSocket)
      if (event.payload.base64) {
        // Ensure device is set if we have a screenshot but no device selected
        // This can happen if WebSocket sends screenshot before device selection
        if (!selectedDevice.value && selectedDeviceSerial.value) {
          const device = devices.value.find(d => d.serial === selectedDeviceSerial.value)
          if (device) {
            selectedDevice.value = device
          }
        }
        
        if (deviceScreenRef.value) {
          deviceScreenRef.value.setScreenshot(event.payload.base64)
        }
      }
      break

    case 'page_source':
      // Display page source (can be collapsed)
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: `页面源（步骤 ${event.payload.step_index + 1}）\n\n${event.payload.page_source}`,
        collapsible: true
      })
      break

    case 'thinking':
      // Find the message for this step_index, or use the last assistant message
      let targetMsg = null
      if (event.payload.step_index !== undefined) {
        // Try to find message by step_index (look for step_start message)
        targetMsg = messages.value
          .slice()
          .reverse()
          .find(msg => msg.role === 'assistant' && msg.stepIndex === event.payload.step_index)
      }
      
      // Fallback to last assistant message
      if (!targetMsg) {
        targetMsg = messages.value
          .slice()
          .reverse()
          .find(msg => msg.role === 'assistant')
      }
      
      if (targetMsg) {
        // Initialize thinking array for multiple LLM calls
        if (!targetMsg.hasOwnProperty('thinkingList')) {
          targetMsg.thinkingList = [] // Array to store multiple thinking contents
          targetMsg.thinking = '' // Keep for backward compatibility
          targetMsg.showThinking = true // Auto-expand to show content
          targetMsg.currentThinkingIndex = 0 // Track current streaming entry
        }
        
        // Capture thinking content
        let newThinking = ''
        if (event.payload.full_text) {
          newThinking = event.payload.full_text
        } else if (event.payload.thinking) {
          newThinking = event.payload.thinking
        } else if (event.payload.thought) {
          newThinking = event.payload.thought
        } else if (event.payload.content) {
          // Streaming content - append to current entry
          if (targetMsg.thinkingList.length === 0) {
            targetMsg.thinkingList.push({ content: '', done: false })
          }
          const lastEntry = targetMsg.thinkingList[targetMsg.thinkingList.length - 1]
          if (!lastEntry.done) {
            lastEntry.content += event.payload.content
          }
        }
        
        // If we have complete thinking text (from full_text/thinking/thought)
        if (newThinking) {
          // Check if this is a new thinking entry or update to existing
          if (event.payload.done) {
            // Complete entry - add as new or update last incomplete
            const lastEntry = targetMsg.thinkingList[targetMsg.thinkingList.length - 1]
            if (lastEntry && !lastEntry.done) {
              lastEntry.content = newThinking
              lastEntry.done = true
            } else {
              targetMsg.thinkingList.push({ content: newThinking, done: true })
            }
          } else {
            // Incomplete/streaming - update or create
            const lastEntry = targetMsg.thinkingList[targetMsg.thinkingList.length - 1]
            if (lastEntry && !lastEntry.done) {
              lastEntry.content = newThinking
            } else {
              targetMsg.thinkingList.push({ content: newThinking, done: false })
            }
          }
        }
        
        // Mark entry as done if event says so
        if (event.payload.done && targetMsg.thinkingList.length > 0) {
          targetMsg.thinkingList[targetMsg.thinkingList.length - 1].done = true
        }
        
        // Update backward-compatible thinking field with all content
        targetMsg.thinking = targetMsg.thinkingList
          .map((entry, i) => `【调用 ${i + 1}】\n${entry.content}`)
          .join('\n\n')
      }
      break

    case 'action':
      // Find the step message and update it with action info
      const actionStepIndex = event.payload.step_index
      let actionTargetMsg = messages.value
        .slice()
        .reverse()
        .find(msg => msg.role === 'assistant' && msg.stepIndex === actionStepIndex)
      
      if (actionTargetMsg) {
        // Generate human-readable action description
        const actionDesc = formatActionDescription(event.payload.action, event.payload.params)
        actionTargetMsg.content += `\n🔧 ${actionDesc}`
        
        // Initialize thinkingList if needed
        if (!actionTargetMsg.hasOwnProperty('thinkingList')) {
          actionTargetMsg.thinkingList = []
          actionTargetMsg.thinking = ''
          actionTargetMsg.showThinking = false
        }
        
        // Add action details to thinking section
        let actionThinking = `【执行动作】${event.payload.action}`
        if (event.payload.params) {
          actionThinking += `\n【参数】${JSON.stringify(event.payload.params, null, 2)}`
        }
        actionTargetMsg.thinkingList.push({ content: actionThinking, done: true, isAction: true })
        
        // Update backward-compatible thinking field
        actionTargetMsg.thinking = actionTargetMsg.thinkingList
          .map((entry, i) => entry.isAction ? entry.content : `【调用 ${i + 1}】\n${entry.content}`)
          .join('\n\n')
      } else {
        // Fallback: create new message with readable description
        const actionDesc = formatActionDescription(event.payload.action, event.payload.params)
        messages.value.push({
          id: Date.now(),
          role: 'assistant',
          content: `🔧 ${actionDesc}`
        })
      }
      break

    case 'step_end':
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: `步骤 ${event.payload.step_index + 1} ${event.payload.success ? '完成' : '失败'}\n耗时：${event.payload.duration_ms}ms${event.payload.error ? `\n错误：${event.payload.error}` : ''}`
      })
      break

    case 'task_end':
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: `任务${event.payload.success ? '完成' : '失败'}`
      })
      isTaskRunning.value = false
      if (wsConnection) {
        wsConnection.close()
        wsConnection = null
      }
      break

    case 'error':
      messages.value.push({
        id: Date.now(),
        role: 'assistant',
        content: `错误：${JSON.stringify(event.payload)}`
      })
      isTaskRunning.value = false
      break

    case 'confirm':
      // Handle confirmation request
      handleConfirmationRequest(event.payload)
      break

    case 'interact':
      // Handle interaction request
      handleInteractionRequest(event.payload)
      break

    case 'takeover':
      // Handle takeover request
      handleTakeoverRequest(event.payload)
      break
  }
}

// Handle confirmation request
function handleConfirmationRequest(payload) {
  const { step_index, message, action } = payload
  
  ElMessageBox.confirm(
    `⚠️ 敏感操作确认\n\n${message}\n\n操作类型：${action}\n步骤：${step_index + 1}`,
    '需要确认',
    {
      confirmButtonText: '确认执行',
      cancelButtonText: '拒绝',
      type: 'warning',
      distinguishCancelAndClose: true,
    }
  )
    .then(() => {
      // User approved
      sendConfirmationResponse(step_index, true)
    })
    .catch(() => {
      // User rejected or closed dialog
      sendConfirmationResponse(step_index, false)
    })
}

// Handle interaction request
function handleInteractionRequest(payload) {
  const { step_index, message, options } = payload
  
  // If options are provided, show selection dialog with radio buttons
  if (options && Array.isArray(options) && options.length > 0) {
    // Create a custom message with radio options
    let optionsHtml = '<div style="margin-top: 10px;">'
    options.forEach((opt, idx) => {
      optionsHtml += `<div style="margin: 8px 0;"><input type="radio" name="interact_option" value="${idx}" id="opt_${idx}" ${idx === 0 ? 'checked' : ''}><label for="opt_${idx}" style="margin-left: 8px;">${opt}</label></div>`
    })
    optionsHtml += '</div>'
    
    ElMessageBox({
      title: '请选择操作选项',
      message: (message || '请从以下选项中选择：') + optionsHtml,
      dangerouslyUseHTMLString: true,
      showCancelButton: true,
      confirmButtonText: '确认',
      cancelButtonText: '取消',
      type: 'info',
      beforeClose: (action, instance, done) => {
        if (action === 'confirm') {
          // Find selected radio button
          const selectedRadio = document.querySelector('input[name="interact_option"]:checked')
          const selectedIndex = selectedRadio ? parseInt(selectedRadio.value) : 0
          const selectedOption = options[selectedIndex] || options[0]
          sendInteractionResponse(step_index, selectedOption)
        } else {
          sendInteractionResponse(step_index, '')
        }
        done()
      },
    }).catch(() => {
      sendInteractionResponse(step_index, '')
    })
  } else {
    // Simple confirmation dialog
    ElMessageBox.confirm(
      message || '请选择操作选项',
      '需要交互',
      {
        confirmButtonText: '继续',
        cancelButtonText: '取消',
        type: 'info',
      }
    )
      .then(() => {
        sendInteractionResponse(step_index, 'continue')
      })
      .catch(() => {
        sendInteractionResponse(step_index, 'cancel')
      })
  }
}

// Handle takeover request
function handleTakeoverRequest(payload) {
  const { reason } = payload
  
  ElMessageBox({
    title: '需要用户手动操作',
    message: reason || '请在设备上完成手动操作，完成后点击"继续"按钮',
    showCancelButton: false,
    confirmButtonText: '继续',
    type: 'warning',
    closeOnClickModal: false,
    closeOnPressEscape: false,
  })
    .then(() => {
      sendTakeoverResume()
    })
    .catch(() => {
      // User closed dialog, still send resume
      sendTakeoverResume()
    })
}

// Send confirmation response
function sendConfirmationResponse(stepIndex, approved) {
  if (!wsConnection || wsConnection.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送确认响应')
    return
  }

  const response = {
    type: 'confirm_response',
    step_index: stepIndex,
    approved: approved
  }

  try {
    wsConnection.send(JSON.stringify(response))
    console.log('发送确认响应:', response)
    ElMessage.success(approved ? '已确认执行' : '已拒绝操作')
  } catch (error) {
    console.error('发送确认响应失败:', error)
    ElMessage.error('发送确认响应失败')
  }
}

// Send interaction response
function sendInteractionResponse(stepIndex, choice) {
  if (!wsConnection || wsConnection.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送交互响应')
    return
  }

  const response = {
    type: 'interact_response',
    step_index: stepIndex,
    choice: choice
  }

  try {
    wsConnection.send(JSON.stringify(response))
    console.log('发送交互响应:', response)
    if (choice) {
      ElMessage.success(`已选择：${choice}`)
    }
  } catch (error) {
    console.error('发送交互响应失败:', error)
    ElMessage.error('发送交互响应失败')
  }
}

// Send takeover resume
function sendTakeoverResume() {
  if (!wsConnection || wsConnection.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送恢复信号')
    return
  }

  const response = {
    type: 'takeover_resume'
  }

  try {
    wsConnection.send(JSON.stringify(response))
    console.log('发送接管恢复信号:', response)
    ElMessage.success('已恢复自动执行')
  } catch (error) {
    console.error('发送接管恢复信号失败:', error)
    ElMessage.error('发送恢复信号失败')
  }
}

// Check if scroll container is at bottom
function isAtBottom(container) {
  if (!container) return true
  const threshold = 50 // 50px threshold to consider "at bottom"
  return container.scrollHeight - container.scrollTop - container.clientHeight <= threshold
}

// Scroll to bottom of messages container
function scrollToBottom() {
  if (!messagesContainer.value) return
  nextTick(() => {
    if (messagesContainer.value) {
      messagesContainer.value.scrollTop = messagesContainer.value.scrollHeight
    }
  })
}

// Handle scroll event
function handleScroll() {
  if (!messagesContainer.value) return
  
  const atBottom = isAtBottom(messagesContainer.value)
  
  // If user scrolls to bottom, enable auto-scroll
  if (atBottom) {
    shouldAutoScroll.value = true
    isUserScrolling.value = false
  } else {
    // User scrolled away from bottom
    isUserScrolling.value = true
    shouldAutoScroll.value = false
  }
  
  // Clear existing timeout
  if (scrollTimeout) {
    clearTimeout(scrollTimeout)
  }
  
  // Set timeout to detect when user stops scrolling
  scrollTimeout = setTimeout(() => {
    isUserScrolling.value = false
    // If user stopped scrolling and is at bottom, enable auto-scroll
    if (isAtBottom(messagesContainer.value)) {
      shouldAutoScroll.value = true
    }
  }, 150) // 150ms after scroll stops
}

// Watch messages and auto-scroll if needed
watch(messages, () => {
  if (shouldAutoScroll.value && !isUserScrolling.value) {
    scrollToBottom()
  }
}, { deep: true, flush: 'post' }) // Use 'post' to ensure DOM is updated

// Also watch message count for better reactivity
watch(() => messages.value.length, () => {
  if (shouldAutoScroll.value && !isUserScrolling.value) {
    scrollToBottom()
  }
})

onMounted(() => {
  loadModels()
  // Only load devices once when page mounts
  loadDevices()
  // Load running task if any
  loadRunningTask()
  // Initial scroll to bottom
  scrollToBottom()
})

// Cleanup WebSocket on unmount
onUnmounted(() => {
  if (wsConnection) {
    wsConnection.close()
    wsConnection = null
  }
  // Scroll timeout cleanup
  if (scrollTimeout) {
    clearTimeout(scrollTimeout)
    scrollTimeout = null
  }
})

// Watch executor connection status - reload devices when executor connects
watch(() => executorStore.connected, (connected) => {
  if (connected) {
    // Only reload devices when executor connects, not periodically
    loadDevices()
    // Restart screenshot polling if device is selected
    if (selectedDeviceSerial.value) {
      handleDeviceChange(selectedDeviceSerial.value)
    }
  }
})

function handleModelSelect(id) {
  quickForm.modelId = id
}

async function handleStopTask() {
  if (!currentTaskID) {
    ElMessage.warning('没有正在运行的任务')
    return
  }
  
  try {
    const { stopUIAgentTask } = await import('@/api/uiagent')
    await stopUIAgentTask(currentTaskID)
    ElMessage.success('任务已停止')
    isTaskRunning.value = false
    if (wsConnection) {
      wsConnection.close()
      wsConnection = null
    }
  } catch (e) {
    console.error('Failed to stop task:', e)
    ElMessage.error(e.message || '停止任务失败')
  }
}

// Load running task on mount
async function loadRunningTask() {
  try {
    const { listUIAgentTasks } = await import('@/api/uiagent')
    const res = await listUIAgentTasks()
    const tasks = res.tasks || []

    // 只看「最新的一条」任务：
    // - 如果最新任务是 running，则恢复对话
    // - 如果最新任务已经中断 / 失败 / 结束，则保持一个全新的聊天页
    if (!tasks.length) {
      return
    }

    // 后端已经按 created_at DESC 排序，这里再兜底按 created_at 排序一次
    tasks.sort((a, b) => {
      const ta = a.created_at ? new Date(a.created_at).getTime() : 0
      const tb = b.created_at ? new Date(b.created_at).getTime() : 0
      return tb - ta
    })

    const latestTask = tasks[0]
    if (!latestTask || latestTask.status !== 'running') {
      // 最新任务不是运行中，直接返回，相当于打开一个全新的聊天页面
      return
    }

    currentTaskID = latestTask.task_id
      isTaskRunning.value = true
      
      // Parse plan steps
      if (latestTask.plan_steps) {
        try {
          planSteps.value = JSON.parse(latestTask.plan_steps)
        } catch (e) {
          console.warn('Failed to parse plan steps:', e)
          planSteps.value = []
        }
      } else {
        planSteps.value = []
      }
      
      // Load task details and restore messages
      const { getUIAgentTask } = await import('@/api/uiagent')
      const taskRes = await getUIAgentTask(latestTask.task_id)
      
      // Restore messages from task
      if (taskRes.task) {
        // Add user prompt message if exists
        if (taskRes.task.user_prompt) {
          messages.value.push({
            id: Date.now() - 10000,
            role: 'user',
            content: taskRes.task.user_prompt
          })
        }
        
        // Add task start message
        if (taskRes.plan_steps && taskRes.plan_steps.length > 0) {
          const planStepsMsg = `任务开始执行\n计划步骤：\n${taskRes.plan_steps.map((s, i) => `${i + 1}. ${s}`).join('\n')}`
          messages.value.push({
            id: Date.now() - 9000,
            role: 'assistant',
            content: planStepsMsg
          })
        }
        
        // Add step messages
        if (taskRes.steps && taskRes.steps.length > 0) {
          taskRes.steps.forEach((step, idx) => {
            let stepName = ''
            if (step.step_index < planSteps.value.length) {
              stepName = `步骤 ${step.step_index + 1}：${planSteps.value[step.step_index]}`
            } else {
              stepName = `步骤 ${step.step_index + 1}（超出计划）`
              if (step.action_name) {
                stepName += `：${step.action_name}`
              }
            }
            
            messages.value.push({
              id: Date.now() - 8000 + idx * 100,
              role: 'assistant',
              content: `开始执行${stepName}`,
              stepIndex: step.step_index,
              thinking: step.thinking || '',
              showThinking: false
            })
            
            if (step.message) {
              messages.value.push({
                id: Date.now() - 8000 + idx * 100 + 50,
                role: 'assistant',
                content: step.message
              })
            }
          })
        }
      }
      
      // Reconnect WebSocket
      connectWebSocket(latestTask.task_id)
  } catch (e) {
    console.error('Failed to load running task:', e)
  }
}

function handleDeviceSelect(serial) {
  if (!serial) {
    selectedDeviceSerial.value = null
    selectedDevice.value = null
    return
  }
  
  // Check if device is online before selecting
  const device = devices.value.find(d => d.serial === serial)
  if (device && device.status !== 'online') {
    ElMessage.warning(t('app.deviceNotOnline') || '设备离线，无法选择')
    return
  }
  
  selectedDeviceSerial.value = serial
  handleDeviceChange(serial)
}
</script>

<style scoped>
.home-container {
  height: 100%;
  overflow: hidden;
  background-color: #f5f7fa;
  display: flex;
  flex-direction: column;
}

.home-layout {
  display: flex;
  flex: 1;
  min-height: 0;
  gap: 20px;
  padding: 20px;
  overflow: hidden;
}

.left-panel {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 16px;
  overflow: hidden;
  min-width: 0;
}

.right-panel {
  flex: 0 0 400px;
  width: 400px;
  display: flex;
  flex-direction: column;
  min-width: 0;
  max-width: 400px;
}

.panel-header {
  text-align: center;
  margin-bottom: 10px;
}

.panel-header h1 {
  margin: 0 0 8px 0;
  font-size: 24px;
}

.subtitle {
  color: #909399;
  margin: 0;
  font-size: 14px;
}

.devices-card,
.quick-start-card {
  flex-shrink: 0;
}

.chat-panel {
  background-color: #f7f8fa;
  border-radius: 12px;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  border: 1px solid #eef0f3;
}

.chat-messages {
  flex: 1;
  overflow-y: auto;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.chat-message {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  max-width: 80%;
}

.chat-message.message-user {
  align-self: flex-end;
  margin-left: auto;
  flex-direction: row-reverse;
}

.chat-message.message-assistant {
  align-self: flex-start;
}

.chat-message .avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background-color: #5865f2;
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 600;
  flex-shrink: 0;
}

.chat-message .avatar.avatar-user {
  background-color: #67c23a;
}

.chat-message .bubble {
  background: #fff;
  border: 1px solid #e3e6eb;
  border-radius: 12px;
  padding: 12px 14px;
  line-height: 1.6;
  color: #3a3a3a;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.chat-message .bubble.bubble-user {
  background: #67c23a;
  color: #fff;
  border-color: #67c23a;
}

.chat-message .bubble.bubble-assistant {
  background: #fff;
  color: #3a3a3a;
}


.thinking-section {
  margin-top: 8px;
  border-top: 1px dashed #e5e7eb;
  padding-top: 8px;
}

.thinking-header {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  color: #606266;
  font-size: 13px;
}

.thinking-content {
  margin-top: 6px;
  background: #f5f7fa;
  border-radius: 6px;
  padding: 8px;
}

.thinking-entry {
  border: 1px solid #ebeef5;
  border-radius: 6px;
  padding: 8px;
  margin-bottom: 8px;
  background: #fff;
}

.thinking-entry:last-child {
  margin-bottom: 0;
}

.thinking-entry-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  color: #606266;
  font-size: 12px;
}

.entry-number {
  font-weight: 600;
  color: #409EFF;
}

.entry-number.action-label {
  color: #E6A23C;
}

.thinking-entry.action-entry {
  border-color: #faecd8;
  background: #fdf6ec;
}

.thinking-entry-content {
  font-size: 13px;
  color: #303133;
  white-space: pre-wrap;
}

.thinking-icon {
  font-size: 12px;
  transition: transform 0.2s;
  color: #909399;
}

.thinking-icon.expanded {
  transform: rotate(90deg);
}

.thinking-label {
  font-size: 12px;
  font-weight: 500;
  color: #909399;
}

.thinking-indicator {
  font-size: 11px;
  color: #c0c4cc;
  margin-left: 4px;
}

.thinking-header:hover .thinking-label {
  color: #5865f2;
}

.thinking-placeholder {
  color: #c0c4cc;
  font-style: italic;
  font-size: 12px;
}

.thinking-content {
  font-size: 12px;
  line-height: 1.5;
  color: #606266;
  background-color: #f5f7fa;
  padding: 8px 10px;
  border-radius: 6px;
  margin-top: 4px;
  border-left: 3px solid #c0c4cc;
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', 'Consolas', 'source-code-pro', monospace;
 /* Limit to 5 lines and allow scrolling when content exceeds the limit */
 max-height: calc(1.5em * 5);
 overflow-y: auto;
 word-break: break-word;
}

.chat-inputs {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.controls-row {
  display: flex;
  gap: 10px;
}

.control-select {
  width: 50%;
}

.prompt-row {
  display: flex;
  gap: 10px;
  align-items: center;
}

.prompt-input {
  flex: 1;
}

.chat-composer {
  background: #f7f8fa;
  border: 1px solid #d9dde3;
  border-radius: 18px;
  padding: 18px;
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.04);
}

.chat-input-shell {
  background: #fff;
  border: 2px solid #d4d8df;
  border-radius: 16px;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.chat-textarea :deep(.el-textarea__inner) {
  border: none;
  box-shadow: none;
  padding: 10px 12px;
  font-size: 18px;
  color: #3a3a3a;
  min-height: 120px;
}

.chat-composer-footer {
  display: flex;
  align-items: center;
  gap: 10px;
  justify-content: flex-end;
}

.pill-dropdown {
  display: inline-flex;
}

.pill-button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: #fff;
  border: 1px solid #d9dde3;
  color: #3a3a3a;
  padding: 8px 14px;
  border-radius: 24px;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.06);
}

.pill-button-text {
  font-size: 14px;
}

.send-btn,
.stop-btn {
  width: 44px;
  height: 44px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
}

.stop-btn {
  min-width: 60px;
  width: auto;
  padding: 0 16px;
  border-radius: 22px;
}

.card-header {
  display: flex;
  align-items: center;
  gap: 8px;
}

.device-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
}

.screen-card {
  height: 100%;
  display: flex;
  flex-direction: column;
  max-height: 100vh;
  overflow: hidden;
  width: 400px;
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
  /* Container will scale to fit while maintaining aspect ratio */
  width: 100%;
  height: 100%;
}

.empty-screen-container {
  background-color: #fff;
}

.screen-wrapper {
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
  padding: 0;
  /* Wrapper will maintain device aspect ratio and scale to fit container */
  /* Width: 100% fills container width, height auto-calculates from aspect-ratio */
  /* max-height: 100% ensures it doesn't exceed container height */
  width: 100%;
  max-width: 100%;
  height: 100%;
  max-height: 100%;
  /* Ensure aspect ratio is maintained */
  flex-shrink: 0;
}

.screen-image {
  width: 100%;
  height: 100%;
  object-fit: contain; /* Maintain aspect ratio and fit within container */
  display: block;
  image-rendering: -webkit-optimize-contrast;
  image-rendering: crisp-edges;
  margin: 0;
  /* Ensure image fills the wrapper */
  min-width: 100%;
  min-height: 100%;
  /* Prevent image from causing layout shifts */
  backface-visibility: hidden;
  transform: translateZ(0); /* Force hardware acceleration */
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
  0% {
    transform: rotate(0deg);
  }
  100% {
    transform: rotate(360deg);
  }
}

:deep(.el-form-item) {
  margin-bottom: 20px;
}

.device-offline {
  color: #909399;
  opacity: 0.6;
}

.offline-badge {
  margin-left: 8px;
  padding: 2px 6px;
  background-color: #f56c6c;
  color: white;
  border-radius: 4px;
  font-size: 12px;
}
</style>
