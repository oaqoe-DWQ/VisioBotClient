<template>
  <div class="cases-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ $t('cases.title') }}</span>
          <div class="card-header-actions">
            <el-button type="primary" @click="refreshCases">
              <el-icon><Refresh /></el-icon>
              {{ $t('cases.refresh') }}
            </el-button>
          </div>
        </div>
      </template>

      <el-table 
        :data="cases" 
        v-loading="loading" 
        style="width: 100%"
        border
      >
        <el-table-column prop="id" :label="$t('cases.id')" width="80" />
        <el-table-column prop="name" :label="$t('cases.caseName')" min-width="200" show-overflow-tooltip />
        <el-table-column prop="device_id" :label="$t('cases.relatedDevice')" width="200" />
        <el-table-column prop="format" :label="$t('cases.format')" width="100">
          <template #default="{ row }">
            <el-tag size="small" :type="row.format === 'adb_json' ? 'success' : 'info'">
              {{ row.format }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" :label="$t('cases.createdAt')" width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column :label="$t('cases.actions')" width="200" fixed="right">
          <template #default="{ row }">
            <el-button 
              size="small" 
              type="primary" 
              @click="handleExecute(row)"
            >
              {{ $t('cases.execute') }}
            </el-button>
            <el-button 
              size="small" 
              type="danger" 
              @click="handleDelete(row)"
            >
              {{ $t('cases.delete') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- Execute Dialog -->
    <el-dialog
      v-model="executeVisible"
      :title="$t('cases.executeTitle')"
      width="500px"
    >
      <div v-if="deviceWarning" class="device-warning">
        <el-alert
          :title="$t('cases.deviceMismatchWarning')"
          type="warning"
          show-icon
          :closable="false"
        >
          <template #default>
            {{ $t('cases.deviceMismatchDesc', { currentDevice: executeForm.deviceId, originalDevice: currentCase?.device_id }) }}
            <br/><br/>
            {{ $t('cases.deviceMismatchHint') }}
          </template>
        </el-alert>
      </div>

      <el-form
        ref="executeFormRef"
        :model="executeForm"
        label-width="100px"
        class="execute-form"
      >
        <el-form-item :label="$t('cases.executeDevice')" required>
          <el-select 
            v-model="executeForm.deviceId" 
            :placeholder="$t('cases.selectDevice')" 
            style="width: 100%"
            @change="checkDeviceMatch"
          >
            <el-option
              v-for="device in devices"
              :key="device.serial"
              :label="device.name || device.serial"
              :value="device.serial"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="$t('cases.assistModel')" required>
          <el-select v-model="executeForm.modelId" :placeholder="$t('cases.selectModelForRecovery')" style="width: 100%">
            <el-option
              v-for="model in models"
              :key="model.id"
              :label="model.name"
              :value="model.id"
            />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <span class="dialog-footer">
          <el-button @click="executeVisible = false">{{ $t('cases.cancel') }}</el-button>
          <el-button type="primary" :loading="executeLoading" @click="confirmExecute">
            {{ $t('cases.startExecute') }}
          </el-button>
        </span>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { listTestCases, deleteTestCase, executeTestCase } from '@/api/testcase'
import { listDevices } from '@/api/device'
import { listModels } from '@/api/model'

const { t } = useI18n()
const router = useRouter()
const cases = ref([])
const loading = ref(false)
const devices = ref([])
const models = ref([])

// Execute dialog
const executeVisible = ref(false)
const executeLoading = ref(false)
const currentCase = ref(null)
const executeForm = reactive({
  deviceId: '',
  modelId: ''
})
const deviceWarning = ref(false)

function formatDate(dateStr) {
  if (!dateStr) return ''
  return new Date(dateStr).toLocaleString('zh-CN')
}

async function refreshCases() {
  loading.value = true
  try {
    const res = await listTestCases()
    cases.value = (res.cases || []).map(c => ({
      ...c,
      id: c.ID || c.id // Normalize ID
    }))
  } catch (e) {
    ElMessage.error(e.message || t('cases.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadDependencies() {
  try {
    const [devRes, modelRes] = await Promise.all([
      listDevices(),
      listModels()
    ])
    devices.value = devRes.devices || []
    models.value = modelRes.models || []
    
    // Set default model if available
    if (models.value.length > 0) {
      executeForm.modelId = models.value[0].id
    }
  } catch (e) {
    console.error('Failed to load dependencies:', e)
  }
}

function handleExecute(row) {
  currentCase.value = row
  // Default to original device if available, otherwise first available
  const originalDevice = devices.value.find(d => d.serial === row.device_id)
  if (originalDevice) {
    executeForm.deviceId = originalDevice.serial
  } else if (devices.value.length > 0) {
    executeForm.deviceId = devices.value[0].serial
  }
  
  checkDeviceMatch()
  executeVisible.value = true
}

function checkDeviceMatch() {
  if (!currentCase.value || !executeForm.deviceId) {
    deviceWarning.value = false
    return
  }
  deviceWarning.value = currentCase.value.device_id !== executeForm.deviceId
}

async function confirmExecute() {
  if (!executeForm.deviceId || !executeForm.modelId) {
    ElMessage.warning(t('cases.selectDeviceAndModel'))
    return
  }

  executeLoading.value = true
  try {
    const res = await executeTestCase(currentCase.value.id, {
      device_id: executeForm.deviceId,
      model_id: executeForm.modelId
    })
    ElMessage.success(t('cases.executeStarted'))
    executeVisible.value = false
    // Navigate to report detail page
    if (res.report_id) {
      router.push(`/reports/${res.report_id}`)
    } else {
      router.push('/reports')
    }
  } catch (e) {
    ElMessage.error(e.message || t('cases.executeFailed'))
  } finally {
    executeLoading.value = false
  }
}

function handleDelete(row) {
  ElMessageBox.confirm(
    t('cases.deleteConfirm'),
    t('cases.warning'),
    {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('cases.cancel'),
      type: 'warning',
    }
  ).then(async () => {
    try {
      await deleteTestCase(row.id)
      ElMessage.success(t('cases.deleteSuccess'))
      refreshCases()
    } catch (e) {
      ElMessage.error(e.message || t('cases.deleteFailed'))
    }
  })
}

onMounted(() => {
  refreshCases()
  loadDependencies()
})
</script>

<style scoped>
.cases-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.device-warning {
  margin-bottom: 20px;
}

.execute-form {
  margin-top: 20px;
}
</style>
