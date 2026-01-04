<template>
  <div class="models-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ t('models.title') }}</span>
          <div class="card-actions">
            <el-select
              v-model="defaultModelId"
              :placeholder="t('models.selectDefault')"
              style="width: 200px; margin-right: 8px"
              @change="handleSetDefault"
            >
              <el-option
                v-for="model in models"
                :key="model.id"
                :label="model.name"
                :value="model.id"
              />
            </el-select>
            <el-button type="primary" @click="handleCreate">
              {{ t('models.newModel') }}
            </el-button>
            <el-button @click="refreshModels" :loading="loading">
              <el-icon><Refresh /></el-icon>
              {{ t('common.refresh') }}
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="models" v-loading="loading" style="width: 100%">
        <el-table-column prop="name" :label="t('models.name')" width="200" />
        <el-table-column prop="provider" :label="t('models.provider')" width="120">
          <template #default="{ row }">
            <el-tag :type="row.provider === 'openai' ? 'success' : 'info'">
              {{ row.provider === 'openai' ? 'OpenAI' : 'Volc Ark' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="base_url" :label="t('models.baseUrl')" min-width="200" show-overflow-tooltip />
        <el-table-column prop="model" :label="t('models.model')" width="180" />
        <el-table-column :label="t('models.supportFormatOutput')" width="140">
          <template #default="{ row }">
            <el-tag :type="row.support_format_output ? 'success' : 'info'">
              {{ row.support_format_output ? t('common.yes') : t('common.no') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('models.isDefault')" width="100">
          <template #default="{ row }">
            <el-tag v-if="row.id === defaultModelId" type="success">
              {{ t('common.yes') }}
            </el-tag>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('models.isFirstCallModel')" width="120">
          <template #default="{ row }">
            <el-tag :type="row.is_first_call_model ? 'success' : 'info'">
              {{ row.is_first_call_model ? t('common.yes') : t('common.no') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.actions')" width="280" fixed="right">
          <template #default="{ row }">
            <el-space :wrap="false">
              <el-button size="small" type="primary" @click="handleDebug(row.id)">
                {{ t('models.debug') }}
              </el-button>
              <el-button size="small" @click="handleEdit(row.id)">
                {{ t('common.edit') }}
              </el-button>
              <el-button size="small" type="danger" @click="handleDelete(row.id)">
                {{ t('common.delete') }}
              </el-button>
            </el-space>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import {
  listModels,
  getDefaultModel,
  deleteModel,
  setDefaultModel
} from '@/api/model'

const { t } = useI18n()
const router = useRouter()

const models = ref([])
const loading = ref(false)
const defaultModelId = ref(0)

async function refreshModels() {
  loading.value = true
  try {
    const res = await listModels()
    models.value = res.models || []
    
    // Load default model
    try {
      const defaultRes = await getDefaultModel()
      if (defaultRes.model) {
        defaultModelId.value = defaultRes.model.id
      }
    } catch (e) {
      console.warn('Failed to load default model:', e)
    }
  } catch (e) {
    ElMessage.error(e.message || t('models.loadFailed'))
  } finally {
    loading.value = false
  }
}

function handleCreate() {
  router.push('/models/new')
}

function handleEdit(id) {
  router.push(`/models/${id}/edit`)
}

function handleDebug(id) {
  router.push(`/models/${id}/edit?debug=true`)
}

async function handleDelete(id) {
  try {
    await ElMessageBox.confirm(
      t('models.deleteConfirm'),
      t('common.warning'),
      {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'warning'
      }
    )
    
    await deleteModel(id)
    ElMessage.success(t('models.deleteSuccess'))
    await refreshModels()
  } catch (e) {
    if (e !== 'cancel') {
      ElMessage.error(e.message || t('models.deleteFailed'))
    }
  }
}

async function handleSetDefault(id) {
  try {
    await setDefaultModel(id)
    ElMessage.success(t('models.setDefaultSuccess'))
    await refreshModels()
  } catch (e) {
    ElMessage.error(e.message || t('models.setDefaultFailed'))
    await refreshModels() // Reload to reset select
  }
}

onMounted(() => {
  refreshModels()
})
</script>

<style scoped>
.models-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.card-actions {
  display: flex;
  gap: 8px;
  align-items: center;
}
</style>

