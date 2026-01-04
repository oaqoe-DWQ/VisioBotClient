<template>
  <div class="tasks-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ t('tasks.title') }}</span>
          <div class="card-header-actions">
            <el-button type="primary" @click="refreshTasks">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
          </div>
        </div>
      </template>

      <!-- Filters -->
      <el-form
        :inline="true"
        :model="searchForm"
        class="filter-form"
        @submit.prevent
      >
        <el-form-item label="提示词">
          <el-input
            v-model="searchForm.keyword"
            placeholder="输入提示词进行模糊搜索"
            clearable
            @keyup.enter="handleSearch"
          />
        </el-form-item>
        <el-form-item label="设备">
          <el-select
            v-model="searchForm.deviceId"
            placeholder="选择设备"
            clearable
            filterable
          >
            <el-option
              v-for="device in devices"
              :key="device.serial"
              :label="device.name || device.serial"
              :value="device.serial"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态" >
          <el-select
            v-model="searchForm.status"
            placeholder="选择状态"
            clearable
            style="width: 150px"
          >
            <el-option
              v-for="item in statusOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">搜索</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>

      <el-table 
        :data="tasks" 
        v-loading="loading" 
        style="width: 100%"
        :row-key="row => row.task_id"
        :expand-row-keys="expandedRows"
        @expand-change="handleExpandChange"
      >
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="task-detail">
              <el-descriptions :column="2" border size="small">
                <el-descriptions-item label="状态">
                  <el-tag :type="getStatusType(row.status)">{{ row.status }}</el-tag>
                </el-descriptions-item>
                <el-descriptions-item label="用户提示" :span="2">
                  <div style="max-width: 600px; word-break: break-word;">{{ row.user_prompt }}</div>
                </el-descriptions-item>
                <el-descriptions-item label="设备ID">{{ row.device_id }}</el-descriptions-item>
                <el-descriptions-item label="模型ID">{{ row.model_id }}</el-descriptions-item>
                <el-descriptions-item label="当前步骤">{{ row.current_step }} / {{ row.max_steps }}</el-descriptions-item>
                <el-descriptions-item label="开始时间">{{ formatDate(row.started_at) }}</el-descriptions-item>
                <el-descriptions-item label="完成时间">{{ formatDate(row.completed_at) }}</el-descriptions-item>
                <el-descriptions-item label="创建时间">{{ formatDate(row.created_at) }}</el-descriptions-item>
                <el-descriptions-item v-if="row.error" label="错误信息" :span="2">
                  <div style="color: #f56c6c; max-width: 600px; word-break: break-word;">{{ row.error }}</div>
                </el-descriptions-item>
                <el-descriptions-item v-if="row.plan_steps" label="计划步骤" :span="2">
                  <div v-if="parsedPlanSteps[row.task_id]">
                    <ol style="margin: 0; padding-left: 20px;">
                      <li v-for="(step, idx) in parsedPlanSteps[row.task_id]" :key="idx" style="margin: 4px 0;">
                        {{ step }}
                      </li>
                    </ol>
                  </div>
                  <div v-else style="color: #909399;">暂无计划步骤</div>
                </el-descriptions-item>
              </el-descriptions>
              <div v-if="taskSteps[row.task_id] && taskSteps[row.task_id].length > 0" class="steps-section">
                <h4 style="margin: 16px 0 8px 0;">执行步骤</h4>
                <el-timeline>
                  <el-timeline-item
                    v-for="step in taskSteps[row.task_id]"
                    :key="step.id"
                    :type="step.success ? 'success' : 'danger'"
                    :timestamp="formatDate(step.started_at)"
                  >
                    <el-card shadow="never" class="step-card">
                      <div class="step-header">
                        <el-tag size="small" type="primary">{{ step.action_name }}</el-tag>
                        <span v-if="step.duration_ms" class="step-duration">{{ step.duration_ms }}ms</span>
                      </div>
                      <div v-if="step.thinking" class="step-thinking">
                        <div class="thinking-label">思考：</div>
                        <div class="thinking-content">{{ step.thinking }}</div>
                      </div>
                      <div v-if="step.error" class="step-error">
                        <el-icon><WarningFilled /></el-icon> {{ step.error }}
                      </div>
                    </el-card>
                  </el-timeline-item>
                </el-timeline>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="user_prompt" label="用户提示" show-overflow-tooltip min-width="200" />
        <el-table-column prop="device_id" label="设备" width="150" />
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="current_step" label="进度" width="100">
          <template #default="{ row }">
            {{ row.current_step }} / {{ row.max_steps }}
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" @click="handleViewDetail(row.task_id)">
              查看详情
            </el-button>
            <el-button 
              v-if="row.status === 'running'" 
              size="small" 
              type="danger" 
              @click="handleStop(row.task_id)"
            >
              停止
            </el-button>
            <el-button
              v-if="row.status === 'completed'"
              size="small"
              type="success"
              @click="handleCreateCase(row)"
            >
              复用为用例
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-wrapper">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next, jumper"
          background
          @current-change="handlePageChange"
          @size-change="handleSizeChange"
        />
      </div>
    </el-card>

    <!-- Create Case Dialog -->
    <el-dialog
      v-model="createCaseVisible"
      title="复用任务为用例"
      width="500px"
      @close="resetCreateCaseForm"
    >
      <el-form
        ref="createCaseFormRef"
        :model="createCaseForm"
        :rules="createCaseRules"
        label-width="80px"
      >
        <el-form-item label="用例名称" prop="name">
          <el-input v-model="createCaseForm.name" placeholder="请输入用例名称" />
        </el-form-item>
        <el-form-item label="描述" prop="description">
          <el-input 
            v-model="createCaseForm.description" 
            type="textarea" 
            :rows="3" 
            placeholder="请输入用例描述" 
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <span class="dialog-footer">
          <el-button @click="createCaseVisible = false">取消</el-button>
          <el-button type="primary" :loading="createCaseLoading" @click="submitCreateCase">
            确定
          </el-button>
        </span>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Refresh, WarningFilled } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { listUIAgentTasks, getUIAgentTask, stopUIAgentTask } from '@/api/uiagent'
import { createCaseFromTask } from '@/api/testcase'
import { listDevices } from '@/api/device'

const { t } = useI18n()
const router = useRouter()

const tasks = ref([])
const loading = ref(false)
const expandedRows = ref([])
const taskSteps = ref({}) // Store steps for each task
const parsedPlanSteps = ref({}) // Store parsed plan steps for each task
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)
const devices = ref([])
const searchForm = reactive({
  keyword: '',
  deviceId: '',
  status: '',
})

// Dialog for creating case
const createCaseVisible = ref(false)
const currentTaskId = ref('')
const createCaseForm = reactive({
  name: '',
  description: ''
})
const createCaseRules = {
  name: [{ required: true, message: '请输入用例名称', trigger: 'blur' }]
}
const createCaseFormRef = ref(null)
const createCaseLoading = ref(false)

const statusOptions = [
  { label: '排队中', value: 'queued' },
  { label: '运行中', value: 'running' },
  { label: '已完成', value: 'completed' },
  { label: '失败', value: 'failed' },
  { label: '已停止', value: 'stopped' },
  { label: '已暂停', value: 'paused' },
]

function getStatusType(status) {
  const types = {
    queued: 'info',
    running: 'warning',
    completed: 'success',
    failed: 'danger',
    stopped: 'info',
    paused: 'warning'
  }
  return types[status] || 'info'
}

function formatDate(dateStr) {
  if (!dateStr) return ''
  try {
    return new Date(dateStr).toLocaleString('zh-CN')
  } catch (e) {
    return dateStr
  }
}

async function refreshTasks() {
  loading.value = true
  try {
    const res = await listUIAgentTasks({
      page: page.value,
      page_size: pageSize.value,
      keyword: searchForm.keyword || undefined,
      device_id: searchForm.deviceId || undefined,
      status: searchForm.status || undefined,
    })
    tasks.value = res.tasks || []
    total.value = res.total || 0
    
    // Parse plan steps for all tasks
    tasks.value.forEach(task => {
      if (task.plan_steps) {
        try {
          parsedPlanSteps.value[task.task_id] = JSON.parse(task.plan_steps)
        } catch (e) {
          console.warn('Failed to parse plan steps for task:', task.task_id, e)
        }
      }
    })
  } catch (e) {
    ElMessage.error(e.message || '加载任务列表失败')
  } finally {
    loading.value = false
  }
}

async function loadDevices() {
  try {
    const res = await listDevices()
    devices.value = res.devices || []
  } catch (e) {
    console.error('Failed to load devices for filter:', e)
  }
}

function handleSearch() {
  page.value = 1
  refreshTasks()
}

function handleReset() {
  searchForm.keyword = ''
  searchForm.deviceId = ''
  searchForm.status = ''
  page.value = 1
  refreshTasks()
}

function handlePageChange(newPage) {
  page.value = newPage
  refreshTasks()
}

function handleSizeChange(newSize) {
  pageSize.value = newSize
  page.value = 1
  refreshTasks()
}

async function handleExpandChange(row, expandedRows) {
  // When a row is expanded, load its steps if not already loaded
  if (expandedRows.includes(row.task_id) && !taskSteps.value[row.task_id]) {
    try {
      const res = await getUIAgentTask(row.task_id)
      taskSteps.value[row.task_id] = res.steps || []
      
      // Parse plan steps if not already parsed
      if (res.plan_steps && !parsedPlanSteps.value[row.task_id]) {
        parsedPlanSteps.value[row.task_id] = res.plan_steps
      }
    } catch (e) {
      console.error('Failed to load task steps:', e)
      ElMessage.error('加载任务详情失败')
    }
  }
}

async function handleViewDetail(taskId) {
  router.push(`/tasks/${taskId}`)
}

async function handleStop(taskId) {
  try {
    await stopUIAgentTask(taskId)
    ElMessage.success('任务已停止')
    await refreshTasks()
  } catch (e) {
    ElMessage.error(e.message || '停止任务失败')
  }
}

function handleCreateCase(row) {
  currentTaskId.value = row.task_id
  createCaseForm.name = row.user_prompt.substring(0, 20)
  createCaseForm.description = `基于任务 ${row.task_id} 创建，原始提示词：${row.user_prompt}`
  createCaseVisible.value = true
}

function resetCreateCaseForm() {
  if (createCaseFormRef.value) {
    createCaseFormRef.value.resetFields()
  }
  createCaseForm.name = ''
  createCaseForm.description = ''
  currentTaskId.value = ''
}

async function submitCreateCase() {
  if (!createCaseFormRef.value) return
  
  await createCaseFormRef.value.validate(async (valid) => {
    if (valid) {
      createCaseLoading.value = true
      try {
        await createCaseFromTask(currentTaskId.value, {
          name: createCaseForm.name,
          description: createCaseForm.description
        })
        ElMessage.success('测试用例创建成功')
        createCaseVisible.value = false
        // Optional: navigate to cases page
        // router.push('/cases')
      } catch (e) {
        ElMessage.error(e.message || '创建用例失败')
      } finally {
        createCaseLoading.value = false
      }
    }
  })
}

onMounted(() => {
  refreshTasks()
  loadDevices()
})
</script>

<style scoped>
.tasks-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.filter-form {
  margin-bottom: 16px;
}

.task-detail {
  padding: 16px;
}

.steps-section {
  margin-top: 20px;
}

.step-card {
  border: 1px solid #ebeef5;
  margin-top: 8px;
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

.step-thinking {
  margin-top: 8px;
  padding: 8px;
  background: #f5f7fa;
  border-radius: 6px;
}

.thinking-label {
  font-size: 12px;
  color: #606266;
  margin-bottom: 4px;
  font-weight: 500;
}

.thinking-content {
  font-size: 13px;
  color: #303133;
  white-space: pre-wrap;
  line-height: 1.5;
}

.step-error {
  display: flex;
  align-items: center;
  gap: 6px;
  color: #f56c6c;
  margin-top: 8px;
}

.pagination-wrapper {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}
</style>
