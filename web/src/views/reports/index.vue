<template>
  <div class="reports-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ $t('reports.title') }}</span>
          <div class="card-header-actions">
            <el-button type="primary" @click="refreshReports">
              <el-icon><Refresh /></el-icon>
              {{ $t('reports.refresh') }}
            </el-button>
          </div>
        </div>
      </template>

      <el-table 
        :data="reports" 
        v-loading="loading" 
        style="width: 100%"
        border
      >
        <el-table-column prop="report_id" :label="$t('reports.reportId')" width="300" show-overflow-tooltip />
        <el-table-column :label="$t('reports.type')" width="120">
          <template #default="{ row }">
            <el-tag size="small" type="info">{{ row.report_type === 'suite' ? $t('reports.typeSuite') : $t('reports.typeCase') }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="case_name" :label="$t('reports.name')" min-width="150" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.report_type === 'suite' ? (row.suite_name || $t('reports.suite')) : row.case_name }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="device_id" :label="$t('reports.executeDevice')" width="250" />
        <el-table-column prop="status" :label="$t('reports.status')" width="100">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="$t('reports.statistics')" width="250">
          <template #default="{ row }">
            <div class="stats-tags">
              <el-tag size="small" type="info">{{ $t('reports.total') }} {{ row.total_steps }}</el-tag>
              <el-tag size="small" type="success">{{ $t('reports.passed') }} {{ row.passed_steps }}</el-tag>
              <el-tag size="small" type="danger" v-if="row.failed_steps > 0">{{ $t('reports.failed') }} {{ row.failed_steps }}</el-tag>
              <el-tag size="small" type="warning" effect="plain" v-if="row.llm_call_count > 0">LLM {{ row.llm_call_count }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="duration_ms" :label="$t('reports.duration')" width="100">
          <template #default="{ row }">
            {{ formatDuration(row.duration_ms) }}
          </template>
        </el-table-column>
        <el-table-column prop="started_at" :label="$t('reports.executeTime')" width="180">
          <template #default="{ row }">
            {{ formatDate(row.started_at) }}
          </template>
        </el-table-column>
        <el-table-column :label="$t('reports.actions')" width="180" fixed="right">
          <template #default="{ row }">
            <el-button 
              size="small" 
              @click="handleView(row)"
            >
              {{ $t('reports.detail') }}
            </el-button>
            <el-button 
              size="small" 
              type="danger" 
              @click="handleDelete(row)"
            >
              {{ $t('reports.delete') }}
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
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { listTestReports, deleteTestReport } from '@/api/testreport'

const { t } = useI18n()
const router = useRouter()
const reports = ref([])
const loading = ref(false)
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)

function getStatusType(status) {
  const map = {
    passed: 'success',
    failed: 'danger',
    running: 'warning',
    stopped: 'info'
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

async function refreshReports() {
  loading.value = true
  try {
    const res = await listTestReports({
      page: page.value,
      page_size: pageSize.value
    })
    reports.value = res.reports || []
    total.value = res.total || 0
  } catch (e) {
    ElMessage.error(e.message || t('reports.loadFailed'))
  } finally {
    loading.value = false
  }
}

function handlePageChange(val) {
  page.value = val
  refreshReports()
}

function handleSizeChange(val) {
  pageSize.value = val
  page.value = 1
  refreshReports()
}

function handleView(row) {
  router.push(`/reports/${row.report_id}`)
}

function handleDelete(row) {
  ElMessageBox.confirm(
    t('reports.deleteConfirm'),
    t('reports.warning'),
    {
      confirmButtonText: t('common.confirm'),
      cancelButtonText: t('common.cancel'),
      type: 'warning',
    }
  ).then(async () => {
    try {
      await deleteTestReport(row.report_id)
      ElMessage.success(t('reports.deleteSuccess'))
      refreshReports()
    } catch (e) {
      ElMessage.error(e.message || t('reports.deleteFailed'))
    }
  })
}

onMounted(() => {
  refreshReports()
})
</script>

<style scoped>
.reports-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.stats-tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.pagination-wrapper {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}
</style>
