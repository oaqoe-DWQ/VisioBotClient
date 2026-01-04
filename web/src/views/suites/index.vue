<template>
  <div class="suites-container">
    <el-card>
      <template #header>
          <div class="card-header">
          <span>{{ $t('suites.title') }}</span>
          <div class="card-header-actions">
            <el-button type="primary" @click="refreshAll">
              {{ $t('suites.refreshCases') }}
            </el-button>
          </div>
        </div>
      </template>

      <!-- Create Suite Dialog -->
      <el-dialog v-model="createDialogVisible" :title="$t('suites.createTitle')" width="480px">
        <el-form :model="newSuite" label-width="80px">
          <el-form-item :label="$t('suites.name')" required>
            <el-input v-model="newSuite.name" :placeholder="$t('suites.namePlaceholder')" />
          </el-form-item>
          <el-form-item :label="$t('suites.description')">
            <el-input v-model="newSuite.description" :placeholder="$t('suites.descriptionPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="createDialogVisible = false">{{ $t('suites.cancel') }}</el-button>
          <el-button type="primary" @click="createSuite">{{ $t('suites.create') }}</el-button>
        </template>
      </el-dialog>

      <div class="suites-content">
        <el-row :gutter="16">
          <el-col :span="12">
            <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:8px;">
              <h4>{{ $t('suites.title') }}</h4>
              <el-button type="primary" size="small" @click="openCreateDialog">{{ $t('suites.new') }}</el-button>
            </div>
            <el-table :data="suites" style="width: 100%" border @row-click="selectSuite" :highlight-current-row="true">
              <el-table-column prop="id" :label="$t('suites.id')" width="90" />
              <el-table-column prop="name" :label="$t('suites.name')" width="380" />
              <el-table-column prop="created_at" :label="$t('suites.createdAt')" width="200">
                <template #default="{ row }">
                  {{ formatDate(row.created_at) }}
                </template>
              </el-table-column>
            </el-table>
          </el-col>

          <el-col :span="12">
            <el-card v-if="selectedSuite">
              <div style="display:flex; justify-content:space-between; align-items:center;">
                <div>
                  <h3>{{ selectedSuite.name }}</h3>
                  <div style="color:#606266">{{ selectedSuite.description }}</div>
                </div>
                <div style="display:flex; gap:8px;">
                  <el-button type="primary" :loading="running" @click="handleRunSuite">{{ $t('suites.runSuite') }}</el-button>
                  <el-button type="danger" @click="handleDeleteSuite">{{ $t('suites.deleteSuite') }}</el-button>
                </div>
              </div>

              <div style="margin-top:12px;">
                <h4>{{ $t('suites.caseList') }}</h4>
                <el-table :data="suiteCases" style="width: 100%" border>
                  <el-table-column prop="id" :label="$t('suites.id')" width="80" />
                  <el-table-column prop="name" :label="$t('suites.caseName')" />
                  <el-table-column :label="$t('suites.actions')" width="120">
                    <template #default="{ row }">
                      <el-button type="danger" size="small" @click="removeCase(row)">{{ $t('suites.remove') }}</el-button>
                    </template>
                  </el-table-column>
                </el-table>

                <div style="margin-top:12px; display:flex; gap:8px; align-items:center;">
                  <el-select v-model="caseToAdd" :placeholder="$t('suites.selectCaseToAdd')" style="flex:1">
                    <el-option v-for="c in availableCases" :key="c.id" :label="c.name" :value="c.id" />
                  </el-select>
                  <el-button type="primary" @click="addCase">{{ $t('suites.addToSuite') }}</el-button>
                </div>

                <div style="margin-top:12px;">
                  <el-form :model="runForm" inline>
                    <el-form-item :label="$t('suites.device')">
                      <el-select v-model="runForm.device_id" :placeholder="$t('suites.selectDevice')" style="width:240px">
                        <el-option
                          v-for="d in devices"
                          :key="d.serial"
                          :label="(d.name || d.serial) + (d.name ? ` (${d.serial})` : '') + (d.status !== 'online' ? ` ${$t('suites.offline')}` : '')"
                          :value="d.serial"
                          :disabled="d.status !== 'online'"
                        />
                      </el-select>
                    </el-form-item>
                    <el-form-item :label="$t('suites.model')">
                      <el-select v-model.number="runForm.model_id" :placeholder="$t('suites.selectModel')" style="width:160px">
                        <el-option
                          v-for="m in models"
                          :key="m.id"
                          :label="m.name"
                          :value="m.id"
                        />
                      </el-select>
                    </el-form-item>
                  </el-form>
                </div>
              </div>
            </el-card>
            <div v-else style="padding:16px">{{ $t('suites.selectSuiteHint') }}</div>
          </el-col>
        </el-row>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { ref, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useExecutorStore } from '@/stores/executor'
import { ElMessage, ElMessageBox } from 'element-plus'
import { listTestCases } from '@/api/testcase'
import { listTestSuites, createTestSuite, getTestSuite, addCaseToSuite, removeCaseFromSuite, deleteTestSuite, executeSuiteById } from '@/api/testsuite'
import { listDevices } from '@/api/device'
import { listModels } from '@/api/model'

const { t } = useI18n()
const executorStore = useExecutorStore()
const suites = ref([])
const availableCases = ref([])
const selectedSuite = ref(null)
const suiteCases = ref([])
const caseToAdd = ref(null)
const running = ref(false)
const devices = ref([])
const models = ref([])
const createDialogVisible = ref(false)
const newSuite = ref({ name: '', description: '' })
const runForm = ref({ device_id: '', model_id: null })

function formatDate(dateStr) {
  if (!dateStr) return ''
  return new Date(dateStr).toLocaleString('zh-CN')
}

async function loadSuites() {
  try {
    const res = await listTestSuites({ page: 1, page_size: 1000 })
    // DEBUG: log raw response from API to help diagnose empty list issue
    console.debug('[suites] listTestSuites response:', res)
    suites.value = (res.suites || []).map(s => ({
      ...s,
      id: s.ID || s.id // Normalize ID to handle potential backend inconsistency
    }))
    // DEBUG: log mapped suites after normalization
    console.debug('[suites] mapped suites:', suites.value)
  } catch (e) {
    ElMessage.error(e.message || t('suites.loadFailed'))
  }
}

async function refreshCases() {
  try {
    const res = await listTestCases({ page: 1, page_size: 1000 })
    availableCases.value = (res.cases || []).map(c => ({
      ...c,
      id: c.ID || c.id // Normalize ID
    }))
  } catch (e) {
    ElMessage.error(e.message || t('suites.loadCaseFailed'))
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
    // set defaults if not already set
    if (!runForm.value.device_id && devices.value.length > 0) {
      runForm.value.device_id = devices.value[0].serial
    }
    if (!runForm.value.model_id && models.value.length > 0) {
      runForm.value.model_id = models.value[0].id
    }
  } catch (e) {
    console.error('Failed to load devices/models:', e)
  }
}

// Refresh both suites and cases (used by header button)
async function refreshAll() {
  await loadSuites()
  await refreshCases()
  await loadDependencies()
}

// When executor connects, reload suites and cases
watch(() => executorStore.connected, (connected) => {
  if (connected) {
    loadSuites()
    refreshCases()
    loadDependencies()
  }
})

async function openCreateDialog() {
  newSuite.value = { name: '', description: '' }
  createDialogVisible.value = true
}

async function createSuite() {
  if (!newSuite.value.name) {
    ElMessage.warning(t('suites.enterSuiteName'))
    return
  }
  try {
    const res = await createTestSuite({
      name: newSuite.value.name,
      description: newSuite.value.description,
      case_ids: []
    })
    ElMessage.success(t('suites.createSuccess'))
    createDialogVisible.value = false
    await loadSuites()
  } catch (e) {
    ElMessage.error(e.message || t('suites.createFailed'))
  }
}

async function selectSuite(row) {
  selectedSuite.value = row
  try {
    const res = await getTestSuite(row.id)
    let ids = res.case_ids || []
    if (typeof ids === 'string') {
      try {
        ids = JSON.parse(ids)
      } catch (e) {
        console.warn('Failed to parse case_ids:', e)
        ids = []
      }
    }
    // find case objects
    suiteCases.value = availableCases.value.filter(c => ids.includes(c.id))
    // default runForm to available device/model if present
    if (devices.value.length > 0 && !runForm.value.device_id) {
      runForm.value.device_id = devices.value[0].serial
    }
    if (models.value.length > 0 && !runForm.value.model_id) {
      runForm.value.model_id = models.value[0].id
    }
  } catch (e) {
    ElMessage.error(e.message || t('suites.loadDetailFailed'))
  }
}

async function addCase() {
  if (!selectedSuite.value) {
    ElMessage.warning(t('suites.selectSuite'))
    return
  }
  if (!caseToAdd.value) {
    ElMessage.warning(t('suites.selectCase'))
    return
  }
  try {
    await addCaseToSuite(selectedSuite.value.id, caseToAdd.value)
    ElMessage.success(t('suites.addSuccess'))
    await selectSuite(selectedSuite.value)
  } catch (e) {
    ElMessage.error(e.message || t('suites.addFailed'))
  }
}

async function removeCase(row) {
  if (!selectedSuite.value) return
  try {
    await removeCaseFromSuite(selectedSuite.value.id, row.id)
    ElMessage.success(t('suites.removeSuccess'))
    await selectSuite(selectedSuite.value)
  } catch (e) {
    ElMessage.error(e.message || t('suites.removeFailed'))
  }
}

async function handleDeleteSuite() {
  if (!selectedSuite.value) return
  try {
    await ElMessageBox.confirm(t('suites.deleteConfirm'), t('suites.warning'), { type: 'warning' })
    await deleteTestSuite(selectedSuite.value.id)
    ElMessage.success(t('suites.deleteSuccess'))
    selectedSuite.value = null
    await loadSuites()
  } catch (e) {
    // canceled or failed
  }
}

const router = useRouter()

async function handleRunSuite() {
  if (!selectedSuite.value) {
    ElMessage.warning(t('suites.selectSuite'))
    return
  }
  if (!runForm.value.device_id || !runForm.value.model_id) {
    ElMessage.warning(t('suites.fillDeviceAndModel'))
    return
  }
  running.value = true
  try {
    const res = await executeSuiteById(selectedSuite.value.id, {
      device_id: runForm.value.device_id,
      model_id: runForm.value.model_id
    })
    ElMessage.success(t('suites.executeSubmitted'))
    // 跳转到测试报告详情页
    if (res.suite_report_id) {
      router.push(`/reports/${res.suite_report_id}`)
    }
  } catch (e) {
    ElMessage.error(e.message || t('suites.submitFailed'))
  } finally {
    running.value = false
  }
}

onMounted(async () => {
  await loadSuites()
  await refreshCases()
  await loadDependencies()
})
</script>

<style scoped>
.suites-container {
  padding: 20px;
}
.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.suites-content {
  margin-top: 12px;
}
.actions {
  padding: 12px;
}
</style>


