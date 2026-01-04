<template>
  <div class="report-detail-container" v-loading="loading">
    <div class="report-layout">
      <!-- Left Panel: Steps and Info -->
      <div class="left-panel">
        <el-card>
          <template #header>
            <div class="card-header">
              <div class="header-left">
                <el-button @click="$router.back()" circle>
                  <el-icon><ArrowLeft /></el-icon>
                </el-button>
                <span class="title">{{ $t('reportDetail.title') }}: {{ report?.report_id }}</span>
              </div>
              <el-tag v-if="report" :type="getStatusType(report.status)">{{ report.status }}</el-tag>
            </div>
          </template>

          <div v-if="report" class="report-meta">
            <el-descriptions :column="2" border>
              <el-descriptions-item :label="report.report_type === 'suite' ? $t('reportDetail.suiteName') : $t('reportDetail.caseName')">
                {{ report.report_type === 'suite' ? (report.suite_name || '-') : (report.case_name || '-') }}
              </el-descriptions-item>
              <el-descriptions-item :label="$t('reportDetail.executeDevice')">{{ report.device_id }}</el-descriptions-item>
              <el-descriptions-item :label="$t('reportDetail.assistModel')">{{ report.model_name || '-' }}</el-descriptions-item>
              <el-descriptions-item :label="$t('reportDetail.executeStatus')">
                 <span :style="{ color: report.status === 'failed' ? 'red' : 'inherit' }">{{ report.status }}</span>
              </el-descriptions-item>
              <el-descriptions-item :label="$t('reportDetail.stepStatistics')">
                <span class="stats-text">
                  {{ $t('reportDetail.total') }}: {{ report.total_steps }} / 
                  <span style="color: green">{{ $t('reportDetail.passed') }}: {{ report.passed_steps }}</span> / 
                  <span style="color: red" v-if="report.failed_steps > 0">{{ $t('reportDetail.failed') }}: {{ report.failed_steps }}</span>
                  <span v-else>{{ $t('reportDetail.failed') }}: 0</span>
                </span>
              </el-descriptions-item>
               <el-descriptions-item :label="$t('reportDetail.llmCalls')">{{ report.llm_call_count }}</el-descriptions-item>
            </el-descriptions>
          </div>

          <div class="steps-section" v-if="report">
            <template v-if="report.report_type !== 'suite'">
              <h3>{{ $t('reportDetail.executeDetail') }}</h3>
              <el-timeline>
                <el-timeline-item
                  v-for="step in steps"
                  :key="step.id"
                  :type="getStepStatusType(step.status)"
                  :timestamp="formatDate(step.started_at)"
                  placement="top"
                >
                  <el-card class="step-card" shadow="hover">
                    <div class="step-header">
                      <div class="step-title">
                        <span class="step-index">#{{ step.step_index + 1 }}</span>
                        <span class="step-action">{{ step.action_name }}</span>
                        <el-tag size="small" :type="getStepStatusType(step.status)">{{ step.status }}</el-tag>
                        <el-tag v-if="step.llm_used" size="small" type="warning" effect="plain">{{ $t('reportDetail.llmIntervene') }}</el-tag>
                      </div>
                      <span class="step-duration">{{ step.duration_ms }}ms</span>
                    </div>

                    <div class="step-desc">{{ step.action_desc }}</div>

                    <div class="step-details">
                      <el-collapse>
                        <el-collapse-item :title="$t('reportDetail.adbCommand')" name="1">
                          <pre class="code-block">{{ step.adb_command }}</pre>
                        </el-collapse-item>
                        <el-collapse-item v-if="step.adb_output" :title="$t('reportDetail.adbOutput')" name="2">
                          <pre class="code-block">{{ step.adb_output }}</pre>
                        </el-collapse-item>
                        <el-collapse-item v-if="step.llm_used" :title="$t('reportDetail.llmDetail')" name="3">
                          <div class="llm-info">
                            <p><strong>{{ $t('reportDetail.triggerReason') }}:</strong> {{ step.llm_reason }}</p>
                            <p><strong>{{ $t('reportDetail.llmAnalysis') }}:</strong></p>
                            <pre class="code-block">{{ step.llm_response }}</pre>
                          </div>
                        </el-collapse-item>
                      </el-collapse>
                    </div>

                    <div v-if="step.error_message" class="step-error">
                      <el-alert :title="step.error_message" type="error" :closable="false" show-icon />
                    </div>

                    <div v-if="step.screenshot_base64" class="step-screenshot">
                      <el-image 
                        :src="`data:image/png;base64,${step.screenshot_base64}`" 
                        :preview-src-list="[`data:image/png;base64,${step.screenshot_base64}`]"
                        fit="contain"
                        style="max-height: 300px"
                      />
                    </div>
                  </el-card>
                </el-timeline-item>
              </el-timeline>
            </template>

            <template v-else>
              <h3>{{ $t('reportDetail.suiteSubReports') }}</h3>
              <el-table :data="childReports" style="width: 100%" border>
                <el-table-column prop="report_id" :label="$t('reports.reportId')" width="300" show-overflow-tooltip />
                <el-table-column prop="case_name" :label="$t('reportDetail.caseName')" min-width="150" show-overflow-tooltip />
                <el-table-column prop="device_id" :label="$t('reportDetail.executeDevice')" width="150" />
                <el-table-column prop="status" :label="$t('reportDetail.status')" width="100">
                  <template #default="{ row }">
                    <el-tag :type="getStatusType(row.status)">{{ row.status }}</el-tag>
                  </template>
                </el-table-column>
                <el-table-column prop="duration_ms" :label="$t('reportDetail.duration')" width="100">
                  <template #default="{ row }">
                    {{ formatDuration(row.duration_ms) }}
                  </template>
                </el-table-column>
                <el-table-column prop="started_at" :label="$t('reportDetail.executeTime')" width="180">
                  <template #default="{ row }">
                    {{ formatDate(row.started_at) }}
                  </template>
                </el-table-column>
                <el-table-column :label="$t('reportDetail.actions')" width="160" fixed="right">
                  <template #default="{ row }">
                    <el-button size="small" @click="handleView(row)">{{ $t('reportDetail.detail') }}</el-button>
                  </template>
                </el-table-column>
              </el-table>
            </template>
          </div>
        </el-card>
      </div>

      <!-- Right Panel: Device Screen -->
      <div class="right-panel">
        <div class="sticky-container">
          <DeviceScreen 
            v-if="report && report.device_id"
            :device-serial="report.device_id"
            :running="report.status === 'running'"
          />
          
          <div class="control-panel" v-if="report && report.status === 'running'">
            <el-button 
              type="danger" 
              class="stop-btn" 
              :icon="VideoPause"
              :loading="stopping"
              @click="handleStop"
            >
              {{ $t('reportDetail.stopExecute') }}
            </el-button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, VideoPause } from '@element-plus/icons-vue'
import { getTestReport, stopTestReport, listTestReports } from '@/api/testreport'
import DeviceScreen from '@/components/DeviceScreen.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const report = ref(null)
const steps = ref([])
const childReports = ref([])
const loading = ref(false)
const stopping = ref(false)
let pollInterval = null

function getStatusType(status) {
  const map = {
    passed: 'success',
    failed: 'danger',
    running: 'warning',
    stopped: 'info'
  }
  return map[status] || 'info'
}

function getStepStatusType(status) {
  const map = {
    passed: 'success',
    failed: 'danger',
    llm_recovered: 'warning',
    skipped: 'info'
  }
  return map[status] || 'info'
}

function formatDate(dateStr) {
  if (!dateStr) return ''
  return new Date(dateStr).toLocaleString('zh-CN')
}

function formatDuration(ms) {
  if (!ms) return '-'
  if (ms < 1000) return `${ms}ms`
  return `${(ms / 1000).toFixed(1)}s`
}

async function loadData(isPolling = false) {
  if (!isPolling) loading.value = true
  try {
    const id = route.params.id
    const res = await getTestReport(id)
    report.value = res.report
    steps.value = res.steps || []
    
    // Check if we should continue polling
    if (res.report.status === 'running') {
      if (!pollInterval) {
        startPolling()
      }
    } else {
      stopPolling()
    }
    // If this report is a suite, load child reports (best-effort)
    if (res.report && res.report.report_type === 'suite') {
      try {
        const listRes = await listTestReports({ page: 1, page_size: 1000 })
        const all = listRes.reports || []
        childReports.value = all.filter(r => r.suite_id === res.report.report_id || r.parent_report_id === res.report.report_id)
      } catch (e2) {
        childReports.value = []
      }
    } else {
      childReports.value = []
    }
  } catch (e) {
    if (!isPolling) ElMessage.error(e.message || t('reportDetail.loadFailed'))
  } finally {
    if (!isPolling) loading.value = false
  }
}

function startPolling() {
  if (pollInterval) return
  pollInterval = setInterval(() => {
    loadData(true)
  }, 2000) // Poll every 2 seconds
}

function stopPolling() {
  if (pollInterval) {
    clearInterval(pollInterval)
    pollInterval = null
  }
}

async function handleStop() {
  try {
    stopping.value = true
    await stopTestReport(report.value.report_id)
    ElMessage.success(t('reportDetail.stopRequested'))
    // Reload immediately
    await loadData(true)
  } catch (e) {
    ElMessage.error(e.message || t('reportDetail.stopFailed'))
  } finally {
    stopping.value = false
  }
}

function handleView(row) {
  router.push(`/reports/${row.report_id}`)
}

onMounted(() => {
  loadData()
})

onUnmounted(() => {
  stopPolling()
})
</script>

<style scoped>
.report-detail-container {
  padding: 20px;
  height: calc(100vh - 40px);
  overflow: hidden;
  box-sizing: border-box;
}

.report-layout {
  display: flex;
  gap: 20px;
  height: 100%;
}

.left-panel {
  flex: 1;
  overflow-y: auto;
  min-width: 0;
}

.right-panel {
  flex: 0 0 380px;
  width: 380px;
}

.sticky-container {
  position: sticky;
  top: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
  height: 100%;
}

.control-panel {
  padding: 16px;
  background: #fff;
  border-radius: 8px;
  box-shadow: 0 2px 12px 0 rgba(0,0,0,0.1);
  display: flex;
  justify-content: center;
}

.stop-btn {
  width: 100%;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.title {
  font-size: 16px;
  font-weight: 500;
}

.report-meta {
  margin-bottom: 24px;
}

.steps-section h3 {
  margin: 0 0 16px 0;
  font-size: 16px;
  color: #303133;
}

.step-card {
  margin-bottom: 8px;
}

.step-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.step-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.step-index {
  font-weight: bold;
  color: #909399;
}

.step-action {
  font-weight: 500;
  font-size: 14px;
}

.step-duration {
  font-size: 12px;
  color: #909399;
}

.step-desc {
  margin-bottom: 12px;
  color: #606266;
}

.code-block {
  background: #f5f7fa;
  padding: 8px;
  border-radius: 4px;
  overflow-x: auto;
  font-family: monospace;
  font-size: 12px;
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
}

.llm-info {
  font-size: 13px;
}

.step-error {
  margin-top: 12px;
}

.step-screenshot {
  margin-top: 12px;
  border: 1px solid #ebeef5;
  border-radius: 4px;
  padding: 4px;
  background: #fafafa;
}

.stats-text {
  font-size: 13px;
}
</style>
