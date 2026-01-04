<template>
  <div class="task-detail-container">
    <el-page-header @back="$router.back()">
      <template #content>
        <span>{{ t('taskDetail.task') }}: {{ task?.id }}</span>
      </template>
    </el-page-header>

    <el-row :gutter="20" class="content-row">
      <!-- Left Column: Steps, LLM Records, Screenshot Tabs -->
      <el-col :span="16">
        <!-- Task Plan Message (Show when plan is ready) -->
        <el-card v-if="planSteps.length > 0" class="plan-message-card">
          <template #header>
            <div class="card-header">
              <span>📋 任务计划已生成</span>
              <el-tag size="small" :type="isWithinPlan ? 'success' : 'warning'">
                {{ isWithinPlan ? '按计划执行' : '超出计划' }}
              </el-tag>
            </div>
          </template>
          <div class="plan-message-content">
            <p class="plan-summary">共 <strong>{{ planSteps.length }}</strong> 个步骤，当前执行第 <strong>{{ currentPlanStepIndex + 1 }}</strong> 步</p>
            <ol class="plan-steps-brief">
              <li 
                v-for="(step, index) in planSteps" 
                :key="index"
                :class="{
                  'step-done': index < currentPlanStepIndex,
                  'step-current': index === currentPlanStepIndex,
                  'step-future': index > currentPlanStepIndex
                }"
              >
                <span class="step-status-icon">
                  <span v-if="index < currentPlanStepIndex">✅</span>
                  <span v-else-if="index === currentPlanStepIndex && task?.status === 'running'">🔄</span>
                  <span v-else>○</span>
                </span>
                {{ step }}
              </li>
            </ol>
          </div>
        </el-card>

        <!-- Current Thinking (Real-time) -->
        <el-card v-if="currentThinking || isThinking" class="thinking-card">
          <template #header>
            <div class="card-header">
              <span>{{ t('taskDetail.aiThinking') }}</span>
              <el-tag v-if="isThinking" type="warning" size="small">
                <el-icon class="is-loading"><Loading /></el-icon>
                {{ t('taskDetail.thinking') }}
              </el-tag>
            </div>
          </template>
          <div class="thinking-content">
            <p v-if="currentThinking">{{ currentThinking }}</p>
            <p v-else class="thinking-placeholder">{{ t('taskDetail.waitingForResponse') }}</p>
          </div>
        </el-card>

        <!-- Tabs: Steps, LLM Records, Latest Screenshot -->
        <el-card class="main-tabs-card">
          <el-tabs v-model="activeTab" type="border-card">
            <!-- Steps Tab -->
            <el-tab-pane name="steps">
              <template #label>
                <span>{{ t('taskDetail.steps') }}</span>
                <el-tag v-if="task?.steps?.length" size="small" type="info" style="margin-left: 6px;">{{ task.steps.length }}</el-tag>
              </template>
              <div class="tab-content">
                <el-timeline>
                  <el-timeline-item
                    v-for="step in task?.steps"
                    :key="step.index"
                    :type="step.success ? 'success' : 'danger'"
                    :timestamp="formatDate(step.start_time)"
                  >
                    <el-card shadow="never" class="step-card">
                      <div class="step-header">
                        <el-tag size="small" type="primary">{{ step.action }}</el-tag>
                        <span v-if="step.duration_ms" class="step-duration">{{ step.duration_ms }}ms</span>
                      </div>
                      
                      <!-- Thought Section -->
                      <div v-if="step.thought" class="step-thought">
                        <div class="thought-label">{{ t('taskDetail.thought') }}</div>
                        <div class="thought-content">{{ step.thought }}</div>
                      </div>
                      
                      <!-- Action Parameters -->
                      <div v-if="step.params" class="step-params">
                        <div class="params-label">{{ t('taskDetail.parameters') }}</div>
                        <code>{{ JSON.stringify(step.params, null, 2) }}</code>
                      </div>

                      <!-- ADB Command -->
                      <div v-if="step.adb_command" class="step-adb">
                        <div class="adb-label">{{ t('taskDetail.adbCommand') }}</div>
                        <pre class="adb-command">{{ step.adb_command }}</pre>
                        <div v-if="step.adb_output" class="adb-label">{{ t('taskDetail.adbOutput') }}</div>
                        <pre v-if="step.adb_output" class="adb-output">{{ step.adb_output }}</pre>
                      </div>

                      <!-- Screenshot Thumbnail -->
                      <div v-if="step.screenshot" class="step-screenshot">
                        <img
                          :src="'data:image/png;base64,' + step.screenshot"
                          :alt="t('taskDetail.screenshot')"
                          @click="showScreenshot(step.screenshot, step.index)"
                        />
                      </div>
                      
                      <p v-if="step.driver_type" class="step-meta">
                        <el-tag size="small" type="info">{{ step.driver_type }}</el-tag>
                      </p>
                      <p v-if="step.error" class="error-text">
                        <el-icon><WarningFilled /></el-icon> {{ step.error }}
                      </p>
                    </el-card>
                  </el-timeline-item>
                </el-timeline>
                <el-empty v-if="!task?.steps?.length" :description="t('taskDetail.noSteps')" />
              </div>
            </el-tab-pane>

            <!-- LLM Records Tab -->
            <el-tab-pane name="llm">
              <template #label>
                <span>大模型调用记录</span>
                <el-tag v-if="interactions.length" size="small" type="info" style="margin-left: 6px;">{{ interactions.length }}</el-tag>
              </template>
              <div class="tab-content">
                <div v-if="interactions.length" class="llm-list-tab">
                  <div
                    v-for="item in interactions"
                    :key="item.id"
                    class="llm-item"
                  >
                    <div class="llm-item-header">
                      <div class="llm-item-main">
                        <el-tag size="small" type="primary">{{ item.request_type }}</el-tag>
                        <span class="llm-time">{{ formatDate(item.created_at) }}</span>
                      </div>
                      <div class="llm-item-meta">
                        <span v-if="item.tokens_used !== undefined">Tokens: {{ item.tokens_used }}</span>
                        <span v-if="item.latency_ms">耗时: {{ item.latency_ms }}ms</span>
                      </div>
                    </div>
                    <el-collapse>
                      <el-collapse-item title="请求内容" name="req">
                        <pre class="llm-json">{{ safePrettyJSON(item.request) }}</pre>
                      </el-collapse-item>
                      <el-collapse-item title="返回内容" name="resp">
                        <pre class="llm-json">{{ safePrettyJSON(item.response) }}</pre>
                      </el-collapse-item>
                    </el-collapse>
                  </div>
                </div>
                <el-empty v-else description="暂无大模型调用记录" />
              </div>
            </el-tab-pane>

            <!-- Latest Screenshot Tab -->
            <el-tab-pane name="screenshot" :label="t('taskDetail.latestScreenshot')">
              <div class="tab-content screenshot-tab-content">
                <ImageGallery
                  v-if="task?.steps?.length"
                  :steps="task.steps"
                  class="embedded-gallery"
                />
                <el-empty v-else :description="t('taskDetail.noScreenshot') || '暂无截图'" />
              </div>
            </el-tab-pane>

            <!-- Live Events Tab -->
            <el-tab-pane name="events">
              <template #label>
                <span>{{ t('taskDetail.liveEvents') }}</span>
                <el-badge v-if="events.length" :value="events.length" :max="99" type="info" style="margin-left: 6px;" />
              </template>
              <div class="tab-content">
                <div class="events-list-tab">
                  <div v-for="(event, i) in events" :key="i" class="event-item">
                    <el-tag size="small" :type="getEventType(event.type)">{{ event.type }}</el-tag>
                    <span class="event-time">{{ formatTime(event.timestamp) }}</span>
                  </div>
                  <el-empty v-if="!events.length" :description="t('taskDetail.noEvents')" />
                </div>
              </div>
            </el-tab-pane>
          </el-tabs>
        </el-card>
      </el-col>
      
      <!-- Right Column: Info, Screenshot, Events -->
      <el-col :span="8">
        <!-- Task Info -->
        <el-card class="info-card">
          <template #header>{{ t('taskDetail.taskInfo') }}</template>
          <el-descriptions :column="1" border size="small">
            <el-descriptions-item :label="t('common.prompt')">{{ task?.prompt }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.device')">{{ task?.device_id }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.platform')">{{ task?.platform }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.maxSteps')">{{ task?.max_steps }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.created')">{{ formatDate(task?.created_at) }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.started')">{{ formatDate(task?.started_at) }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.completed')">{{ formatDate(task?.completed_at) }}</el-descriptions-item>
          </el-descriptions>
          
          <div class="action-buttons">
            <el-button 
              v-if="task?.status === 'queued'" 
              type="success" 
              @click="handleRun"
            >
              {{ t('common.run') }}
            </el-button>
            <el-button 
              v-if="task?.status === 'running'" 
              type="warning" 
              @click="handleStep"
            >
              {{ t('common.step') }}
            </el-button>
            <el-button 
              v-if="task?.status === 'running'" 
              type="danger" 
              @click="handleStop"
            >
              {{ t('common.stop') }}
            </el-button>
          </div>
        </el-card>

        <!-- Plan Steps Card -->
        <el-card v-if="planSteps.length > 0" class="plan-steps-card">
          <template #header>
            <div class="card-header">
              <span>执行进度</span>
              <div class="plan-status">
                <el-tag size="small" :type="isWithinPlan ? 'success' : 'warning'">
                  {{ isWithinPlan ? '按计划执行' : '超出计划' }}
                </el-tag>
                <el-tag size="small" type="info" style="margin-left: 4px;">{{ currentPlanStepIndex + 1 }}/{{ planSteps.length }}</el-tag>
              </div>
            </div>
          </template>
          <div class="plan-steps-list">
            <div 
              v-for="(planStep, index) in planSteps" 
              :key="index" 
              :class="['plan-step-item', getPlanStepClass(index)]"
            >
              <div class="plan-step-marker">
                <el-icon v-if="index < currentPlanStepIndex" class="step-done"><Check /></el-icon>
                <el-icon v-else-if="index === currentPlanStepIndex && task?.status === 'running'" class="step-running is-loading"><Loading /></el-icon>
                <span v-else class="step-pending">{{ index + 1 }}</span>
              </div>
              <div class="plan-step-content">
                <span class="plan-step-text">{{ planStep }}</span>
                <el-tag v-if="index === currentPlanStepIndex && task?.status === 'running'" size="small" type="primary" class="step-tag">执行中</el-tag>
                <el-tag v-else-if="index < currentPlanStepIndex" size="small" type="success" class="step-tag">已完成</el-tag>
              </div>
            </div>
          </div>
        </el-card>

      </el-col>
    </el-row>

    <!-- Screenshot Preview Dialog -->
    <el-dialog v-model="screenshotDialogVisible" :title="t('taskDetail.screenshots')" width="80%" class="screenshot-dialog">
      <ImageGallery
        :steps="task?.steps || []"
        :initialStepIndex="previewStepIndex"
      />
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Loading, WarningFilled, Check } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { runTask, stepTask, stopTask } from '@/api/task'
import { getUIAgentTask } from '@/api/uiagent'
import { useExecutorStore } from '@/stores/executor'
import ImageGallery from '@/components/ImageGallery.vue'

const { t } = useI18n()

const route = useRoute()
const executorStore = useExecutorStore()

// Task data
const task = ref(null)
const events = ref([])
const interactions = ref([])
const planSteps = ref([])
const currentPlanStepIndex = ref(0)
let ws = null

// Thinking state (real-time from WebSocket)
const currentThinking = ref('')
const isThinking = ref(false)

// Screenshot state
const latestScreenshot = ref('')
const screenshotDialogVisible = ref(false)
const previewScreenshot = ref('')
const previewStepIndex = ref(null)
const activeTab = ref('steps')

// Computed: get latest screenshot from task steps
const computedLatestScreenshot = computed(() => {
  if (latestScreenshot.value) return latestScreenshot.value
  const steps = task.value?.steps || []
  for (let i = steps.length - 1; i >= 0; i--) {
    if (steps[i].screenshot) return steps[i].screenshot
  }
  return ''
})

// Computed: check if execution is within plan
const isWithinPlan = computed(() => {
  if (planSteps.value.length === 0) return true
  // If current step index is within plan steps range, it's within plan
  return currentPlanStepIndex.value < planSteps.value.length
})

function getStatusType(status) {
  const types = {
    queued: 'info',
    running: 'warning',
    succeeded: 'success',
    failed: 'danger',
    stopped: 'info'
  }
  return types[status || ''] || 'info'
}

function getEventType(type) {
  const types = {
    step_start: 'info',
    step_end: 'success',
    action: 'warning',
    thinking: 'primary',
    error: 'danger',
    screenshot: 'info',
    task_start: 'success',
    task_end: 'info',
    confirm: 'warning',
    takeover: 'warning'
  }
  return types[type] || 'info'
}

function getPlanStepClass(index) {
  if (index < currentPlanStepIndex.value) return 'step-completed'
  if (index === currentPlanStepIndex.value) return 'step-active'
  return 'step-pending'
}

function safePrettyJSON(str) {
  if (!str) return ''
  try {
    const obj = JSON.parse(str)
    return JSON.stringify(obj, null, 2)
  } catch (e) {
    return str
  }
}

function parseActionParams(str) {
  if (!str) return {}
  try {
    return JSON.parse(str)
  } catch (e) {
    // action_params may be in Python function call format like: do(action="tap", ...)
    // Return as a string display object
    return { raw: str }
  }
}

function formatDate(dateStr) {
  if (!dateStr) return '-'
  return new Date(dateStr).toLocaleString()
}

function formatTime(dateStr) {
  return new Date(dateStr).toLocaleTimeString()
}

function showScreenshot(base64, stepIndex) {
  previewScreenshot.value = base64
  if (typeof stepIndex === 'number') {
    previewStepIndex.value = stepIndex
  } else if (base64 && task.value?.steps) {
    const found = task.value.steps.find(s => s.screenshot === base64)
    previewStepIndex.value = found ? found.index : null
  } else {
    previewStepIndex.value = null
  }
  screenshotDialogVisible.value = true
}

async function loadTask() {
  try {
    const res = await getUIAgentTask(route.params.id)
    if (res.task) {
      // Convert UI agent task to legacy task format used by this page
      task.value = {
        id: res.task.task_id,
        prompt: res.task.user_prompt,
        device_id: res.task.device_id,
        platform: 'android', // Default to android
        status: res.task.status,
        max_steps: res.task.max_steps,
        created_at: res.task.created_at,
        started_at: res.task.started_at,
        completed_at: res.task.completed_at,
        error: res.task.error,
        steps: (res.steps || []).map(step => ({
          index: step.step_index,
          action: step.action_name,
          params: parseActionParams(step.action_params),
          thought: step.thinking,
          message: step.message,
          screenshot: step.screenshot_base64,
          success: step.success,
          error: step.error,
          duration_ms: step.duration_ms,
          start_time: step.started_at,
          driver_type: step.current_app
        }))
      }
      interactions.value = res.interactions || []
      // Load plan steps
      planSteps.value = res.plan_steps || []
      // Update current step index
      currentPlanStepIndex.value = res.task.current_step || 0
    }
  } catch (e) {
    ElMessage.error(e.message || t('taskDetail.loadFailed'))
  }
}

async function handleRun() {
  try {
    await runTask(task.value.id)
    ElMessage.success(t('taskDetail.taskStarted'))
    await loadTask()
    connectWebSocket()
  } catch (e) {
    ElMessage.error(e.message || t('taskDetail.startFailed'))
  }
}

async function handleStep() {
  try {
    await stepTask(task.value.id)
    await loadTask()
  } catch (e) {
    ElMessage.error(e.message || t('taskDetail.stepFailed'))
  }
}

async function handleStop() {
  try {
    await stopTask(task.value.id)
    ElMessage.success(t('taskDetail.taskStopped'))
    await loadTask()
    // Clear thinking state
    currentThinking.value = ''
    isThinking.value = false
  } catch (e) {
    ElMessage.error(e.message || t('taskDetail.stopFailed'))
  }
}

function handleWebSocketEvent(event) {
  // Add to events list
  events.value.unshift(event)
  if (events.value.length > 50) {
    events.value.pop()
  }

  // Handle specific event types
  switch (event.type) {
    case 'task_start':
      // Update plan steps if available
      if (event.payload?.plan_steps) {
        planSteps.value = event.payload.plan_steps
      }
      break

    case 'task_plan_ready':
      // Update plan steps when planning is complete
      if (event.payload?.plan_steps) {
        planSteps.value = event.payload.plan_steps
      }
      break

    case 'step_start':
      isThinking.value = true
      currentThinking.value = ''
      // Update current step index
      if (typeof event.payload?.step_index === 'number') {
        currentPlanStepIndex.value = event.payload.step_index
      }
      break

    case 'thinking':
      // Real-time thinking update (streaming tokens or final thought)
      if (event.payload?.content) {
        // streaming token chunk
        currentThinking.value += event.payload.content
      } else if (event.payload?.thought) {
        // direct thought string (non-stream)
        currentThinking.value = event.payload.thought
      }
      // If stream is done, event.payload.done === true and full_text contains complete content
      if (event.payload?.done) {
        isThinking.value = false
        if (event.payload?.full_text) {
          // replace current thinking with full text
          currentThinking.value = event.payload.full_text
          // push a temporary LLM interaction entry for UI (so user can view in LLM Records)
          interactions.value.unshift({
            id: `stream-${Date.now()}`,
            request_type: 'stream',
            request: '',
            response: event.payload.full_text,
            created_at: new Date().toISOString(),
            latency_ms: 0
          })
          if (interactions.value.length > 100) interactions.value.pop()
          // If the payload includes step_index, attach thought to that step
          const si = event.payload.step_index
          if (typeof si === 'number' && task.value && task.value.steps) {
            const step = task.value.steps.find(s => s.index === si)
            if (step) step.thought = event.payload.full_text
          }
        }
      } else {
        isThinking.value = true
      }
      break

    case 'action':
      // Action determined, show thought if available
      if (event.payload?.thought) {
        currentThinking.value = event.payload.thought
      }
      isThinking.value = false
      break

    case 'screenshot':
      // Update latest screenshot
      if (event.payload?.screenshot) {
        latestScreenshot.value = event.payload.screenshot
      }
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

    case 'step_end':
      isThinking.value = false
      loadTask()
      break

    case 'task_end':
      isThinking.value = false
      currentThinking.value = ''
      loadTask()
      break

    case 'error':
      isThinking.value = false
      loadTask()
      break
  }
}

function connectWebSocket() {
  ws = executorStore.connectTaskWebSocket(
    route.params.id,
    handleWebSocketEvent
  )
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
    .catch((action) => {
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
  const wsSocket = executorStore.ws
  if (!wsSocket || wsSocket.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送确认响应')
    return
  }

  const response = {
    type: 'confirm_response',
    step_index: stepIndex,
    approved: approved
  }

  try {
    wsSocket.send(JSON.stringify(response))
    console.log('发送确认响应:', response)
  } catch (error) {
    console.error('发送确认响应失败:', error)
    ElMessage.error('发送确认响应失败')
  }
}

// Send interaction response
function sendInteractionResponse(stepIndex, choice) {
  const wsSocket = executorStore.ws
  if (!wsSocket || wsSocket.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送交互响应')
    return
  }

  const response = {
    type: 'interact_response',
    step_index: stepIndex,
    choice: choice
  }

  try {
    wsSocket.send(JSON.stringify(response))
    console.log('发送交互响应:', response)
  } catch (error) {
    console.error('发送交互响应失败:', error)
    ElMessage.error('发送交互响应失败')
  }
}

// Send takeover resume
function sendTakeoverResume() {
  const wsSocket = executorStore.ws
  if (!wsSocket || wsSocket.readyState !== WebSocket.OPEN) {
    ElMessage.error('WebSocket 未连接，无法发送恢复信号')
    return
  }

  const response = {
    type: 'takeover_resume'
  }

  try {
    wsSocket.send(JSON.stringify(response))
    console.log('发送接管恢复信号:', response)
  } catch (error) {
    console.error('发送接管恢复信号失败:', error)
    ElMessage.error('发送恢复信号失败')
  }
}

// Watch task status to auto-connect WebSocket
watch(
  () => task.value?.status,
  (newStatus) => {
    if (newStatus === 'running' && !ws) {
      connectWebSocket()
    }
  }
)

onMounted(async () => {
  await loadTask()
  if (task.value?.status === 'running') {
    connectWebSocket()
  }
})

onUnmounted(() => {
  if (ws) {
    ws.close()
    ws = null
  }
})
</script>

<style scoped>
.task-detail-container {
  padding: 20px;
  background-color: #f5f7fa;
  min-height: 100%;
  box-sizing: border-box;
}

.task-detail-container :deep(.el-page-header__back) {
  color: #303133;
}

.task-detail-container :deep(.el-page-header__icon) {
  color: #303133;
}

.content-row {
  margin-top: 20px;
  max-width: 1280px;
  margin-left: auto;
  margin-right: auto;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

/* Thinking */
.thinking-card {
  margin-bottom: 20px;
}

.thinking-content {
  white-space: pre-wrap;
  line-height: 1.5;
}

.thinking-placeholder {
  color: #909399;
}

/* Steps */
.step-card {
  border: 1px solid #ebeef5;
}

.step-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.step-duration {
  font-size: 12px;
  color: #909399;
}

.step-thought {
  margin-top: 8px;
  padding: 8px;
  background: #f5f7fa;
  border-radius: 6px;
}

.thought-label {
  font-size: 12px;
  color: #606266;
  margin-bottom: 4px;
}

.thought-content {
  font-size: 13px;
  color: #303133;
  white-space: pre-wrap;
}

.step-params {
  margin-top: 8px;
}

.params-label {
  font-size: 12px;
  color: #606266;
  margin-bottom: 4px;
}

.step-params code {
  display: block;
  padding: 8px;
  background: #0b1020;
  color: #e5e7eb;
  border-radius: 6px;
  font-size: 12px;
  overflow-x: auto;
}

.step-adb {
  margin-top: 8px;
}

.adb-label {
  font-size: 12px;
  color: #606266;
  margin-bottom: 4px;
}

.adb-command, .adb-output {
  display: block;
  padding: 8px;
  background: #f8f9fa;
  color: #303133;
  border-radius: 6px;
  font-size: 12px;
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
  overflow-x: auto;
  border: 1px solid #ebeef5;
  white-space: pre-wrap;
  word-break: break-all;
}

.step-screenshot img {
  margin-top: 10px;
  width: 100%;
  max-width: 320px;
  border-radius: 6px;
  cursor: pointer;
  border: 1px solid #ebeef5;
}

.step-meta {
  margin-top: 8px;
}

/* Right panel */
.info-card {
  margin-bottom: 20px;
}

.action-buttons {
  margin-top: 16px;
  display: flex;
  gap: 8px;
}

.screenshot-card {
  margin-bottom: 20px;
}

.latest-screenshot {
  width: 100%;
  border-radius: 8px;
  cursor: pointer;
  border: 1px solid #ebeef5;
}

.preview-screenshot {
  width: 100%;
  border-radius: 8px;
}

.events-list-tab {
  display: flex;
  flex-direction: column;
}

.event-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 0;
  border-bottom: 1px solid #eee;
}

.event-item:last-child {
  border-bottom: none;
}

.event-time {
  font-size: 12px;
  color: #909399;
}

/* Tabs */
.main-tabs-card {
  margin-bottom: 20px;
}

.main-tabs-card :deep(.el-tabs__content) {
  padding: 0;
}

.tab-content {
  max-height: 600px;
  overflow-y: auto;
  padding: 16px;
}

.llm-list-tab {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.screenshot-tab-content {
  display: flex;
  flex-direction: column;
  align-items: center;
}

.embedded-gallery {
  width: 100%;
}

.embedded-gallery :deep(.preview-image) {
  max-height: 450px;
}

.llm-item {
  padding-bottom: 8px;
  border-bottom: 1px solid #ebeef5;
}

.llm-item:last-child {
  border-bottom: none;
}

.llm-item-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;
  gap: 8px;
}

.llm-item-main {
  display: flex;
  align-items: center;
  gap: 8px;
}

.llm-item-meta {
  display: flex;
  gap: 8px;
  font-size: 12px;
  color: #909399;
}

.llm-time {
  font-size: 12px;
  color: #909399;
}

.llm-json {
  background-color: #0b1020;
  color: #e5e7eb;
  padding: 8px;
  border-radius: 6px;
  font-size: 12px;
  overflow-x: auto;
  margin: 0;
  font-family: 'Monaco', 'Menlo', 'Consolas', 'Courier New', monospace;
}

.error-text {
  display: flex;
  align-items: center;
  gap: 6px;
  color: #F56C6C;
}

/* Plan Message Card */
.plan-message-card {
  margin-bottom: 20px;
  border-left: 4px solid #409EFF;
}

.plan-message-content {
  padding: 0;
}

.plan-summary {
  margin: 0 0 12px 0;
  color: #606266;
  font-size: 14px;
}

.plan-summary strong {
  color: #409EFF;
  font-size: 16px;
}

.plan-steps-brief {
  margin: 0;
  padding-left: 20px;
  list-style: none;
}

.plan-steps-brief li {
  padding: 6px 0;
  font-size: 13px;
  color: #606266;
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.plan-steps-brief li.step-done {
  color: #67C23A;
}

.plan-steps-brief li.step-current {
  color: #409EFF;
  font-weight: 500;
}

.plan-steps-brief li.step-future {
  color: #909399;
}

.step-status-icon {
  flex-shrink: 0;
  width: 18px;
}

/* Plan Steps Card */
.plan-steps-card {
  margin-bottom: 20px;
}

.plan-status {
  display: flex;
  align-items: center;
}

.plan-steps-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.plan-step-item {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 10px;
  border-radius: 8px;
  transition: all 0.3s ease;
}

.plan-step-item.step-completed {
  background-color: #f0f9eb;
}

.plan-step-item.step-active {
  background-color: #ecf5ff;
  border: 1px solid #409EFF;
}

.plan-step-item.step-pending {
  background-color: #f5f7fa;
}

.plan-step-marker {
  flex-shrink: 0;
  width: 24px;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
}

.plan-step-marker .step-done {
  color: #67C23A;
  font-size: 18px;
}

.plan-step-marker .step-running {
  color: #409EFF;
  font-size: 18px;
}

.plan-step-marker .step-pending {
  width: 20px;
  height: 20px;
  background-color: #dcdfe6;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: #909399;
}

.plan-step-content {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.plan-step-text {
  font-size: 14px;
  color: #303133;
  line-height: 1.5;
  flex: 1;
}

.step-tag {
  flex-shrink: 0;
}

.step-active .plan-step-text {
  font-weight: 500;
  color: #409EFF;
}

.step-completed .plan-step-text {
  color: #67C23A;
}

/* Screenshot Dialog - limit height to viewport */
:deep(.screenshot-dialog) {
  .el-dialog {
    max-height: 90vh;
    margin-top: 5vh !important;
    margin-bottom: 5vh !important;
    display: flex;
    flex-direction: column;
  }
  .el-dialog__body {
    flex: 1;
    overflow: auto;
    padding: 10px 20px;
  }
}
</style>
