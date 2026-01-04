<template>
  <div class="model-edit-container">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>{{ isEdit ? t('models.editModel') : t('models.newModel') }}</span>
          <el-button @click="handleCancel">{{ t('common.cancel') }}</el-button>
        </div>
      </template>

      <el-form :model="form" :rules="rules" ref="formRef" label-width="120px">
        <el-form-item :label="t('models.name')" prop="name">
          <el-input v-model="form.name" :placeholder="t('models.namePlaceholder')" />
        </el-form-item>

        <el-form-item :label="t('models.provider')" prop="provider">
          <el-select v-model="form.provider" :placeholder="t('models.selectProvider')" style="width: 100%">
            <el-option label="OpenAI" value="openai" />
            <el-option label="Volc Ark" value="volc-ark" />
          </el-select>
        </el-form-item>

        <el-form-item :label="t('models.baseUrl')" prop="base_url">
          <el-input v-model="form.base_url" :placeholder="t('models.baseUrlPlaceholder')" />
        </el-form-item>

        <el-form-item :label="t('models.apiKey')" prop="api_key">
          <el-input
            v-model="form.api_key"
            type="password"
            :placeholder="t('models.apiKeyPlaceholder')"
            show-password
          />
        </el-form-item>

        <el-form-item :label="t('models.model')" prop="model">
          <el-input v-model="form.model" :placeholder="t('models.modelPlaceholder')" />
        </el-form-item>

        <el-form-item :label="t('models.supportFormatOutput')">
          <el-switch
            v-model="form.support_format_output"
            :active-text="t('common.yes')"
            :inactive-text="t('common.no')"
          />
          <div style="margin-top: 8px; color: #909399; font-size: 12px">
            {{ t('models.supportFormatOutputDesc') }}
          </div>
        </el-form-item>

        <el-form-item :label="t('models.reasoningEffort')">
          <el-select v-model="form.reasoning_effort" :placeholder="t('models.reasoningEffortPlaceholder')" clearable>
            <el-option label="不设置" value="" />
            <el-option label="不思考" value="minimal" />
            <el-option label="低思考" value="low" />
            <el-option label="中等思考" value="medium" />
            <el-option label="高思考" value="high" />
          </el-select>
          <div style="margin-top: 8px; color: #909399; font-size: 12px">
            {{ t('models.reasoningEffortDesc') }}
          </div>
        </el-form-item>

        <el-form-item :label="t('models.isFirstCallModel')">
          <el-switch
            v-model="form.is_first_call_model"
            :active-text="t('common.yes')"
            :inactive-text="t('common.no')"
          />
          <div style="margin-top: 8px; color: #909399; font-size: 12px">
            {{ t('models.isFirstCallModelDesc') }}
          </div>
        </el-form-item>

        <el-form-item>
          <el-space>
            <el-button type="primary" @click="handleSave" :loading="saving">
              {{ t('common.save') }}
            </el-button>
            <el-button @click="handleTestConnection" :loading="testingConnection">
              {{ t('models.testConnection') }}
            </el-button>
            <el-button @click="handleTestRequest" :loading="testingRequest">
              {{ t('models.testRequest') }}
            </el-button>
          </el-space>
        </el-form-item>

        <el-form-item v-if="testResponse">
          <el-card class="test-response-card" shadow="never">
            <template #header>
              <span>{{ t('models.response') }}</span>
            </template>
            <div class="response-content">{{ formatResponse(testResponse) }}</div>
          </el-card>
        </el-form-item>
      </el-form>

      <!-- Debug Section -->
      <el-divider>{{ t('models.debug') }}</el-divider>
      
      <div class="debug-section">
        <el-input
          v-model="debugMessage"
          type="textarea"
          :rows="3"
          :placeholder="t('models.debugPlaceholder')"
          style="margin-bottom: 12px"
        />
        <el-button
          type="primary"
          @click="handleDebug"
          :loading="debugging"
          :disabled="!form.id || !debugMessage.trim()"
        >
          {{ t('models.send') }}
        </el-button>
        
        <div v-if="debugResponse" class="debug-response">
          <el-divider>{{ t('models.response') }}</el-divider>
          <div class="response-content">{{ debugResponse }}</div>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import {
  getModel,
  createModel,
  updateModel,
  testConnection,
  testRequest,
  debugChat
} from '@/api/model'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const formRef = ref(null)
const isEdit = computed(() => !!route.params.id)
const modelId = computed(() => route.params.id)

const form = reactive({
  id: null,
  name: '',
  provider: 'openai',
  base_url: '',
  api_key: '',
  model: '',
  support_format_output: true,
  reasoning_effort: '',
  is_first_call_model: false
})

const rules = {
  name: [{ required: true, message: t('models.nameRequired'), trigger: 'blur' }],
  provider: [{ required: true, message: t('models.providerRequired'), trigger: 'change' }],
  base_url: [{ required: true, message: t('models.baseUrlRequired'), trigger: 'blur' }],
  api_key: [{ required: true, message: t('models.apiKeyRequired'), trigger: 'blur' }],
  model: [{ required: true, message: t('models.modelRequired'), trigger: 'blur' }]
}

const saving = ref(false)
const testingConnection = ref(false)
const testingRequest = ref(false)
const debugging = ref(false)
const debugMessage = ref('')
const debugResponse = ref('')
const testResponse = ref('')

async function loadModel() {
  if (!isEdit.value) return
  
  try {
    const res = await getModel(modelId.value)
    if (res.model) {
      Object.assign(form, {
        name: res.model.name,
        provider: res.model.provider,
        base_url: res.model.base_url,
        api_key: res.model.api_key,
        model: res.model.model,
        support_format_output: res.model.support_format_output !== undefined ? res.model.support_format_output : true,
        reasoning_effort: res.model.reasoning_effort || '',
        is_first_call_model: res.model.is_first_call_model || false
      })
      form.id = res.model.id
    }
  } catch (e) {
    ElMessage.error(e.message || t('models.loadFailed'))
    router.push('/models')
  }
}

async function handleSave() {
  if (!formRef.value) return
  
  await formRef.value.validate(async (valid) => {
    if (!valid) return
    
    saving.value = true
    try {
      if (isEdit.value) {
        await updateModel(modelId.value, form)
        ElMessage.success(t('models.updateSuccess'))
      } else {
        await createModel(form)
        ElMessage.success(t('models.createSuccess'))
      }
      router.push('/models')
    } catch (e) {
      ElMessage.error(e.message || (isEdit.value ? t('models.updateFailed') : t('models.createFailed')))
    } finally {
      saving.value = false
    }
  })
}

async function handleTestConnection() {
  if (!formRef.value) return
  
  // Validate required fields
  if (!form.base_url) {
    ElMessage.warning(t('models.fillBaseUrl'))
    return
  }
  
  // For new models, we need to create a temporary model or test directly
  if (!isEdit.value) {
    ElMessage.warning(t('models.saveFirst'))
    return
  }
  
  testingConnection.value = true
  try {
    const res = await testConnection(modelId.value)
    if (res.success) {
      ElMessage.success(res.message || t('models.connectionSuccess'))
    } else {
      ElMessage.error(res.message || t('models.connectionFailed'))
    }
  } catch (e) {
    ElMessage.error(e.message || t('models.connectionFailed'))
  } finally {
    testingConnection.value = false
  }
}

async function handleTestRequest() {
  if (!formRef.value) return
  
  // Validate required fields
  if (!form.base_url || !form.api_key || !form.model) {
    ElMessage.warning(t('models.fillRequiredFields'))
    return
  }
  
  if (!isEdit.value) {
    ElMessage.warning(t('models.saveFirst'))
    return
  }
  
  testingRequest.value = true
  testResponse.value = ''
  try {
    const res = await testRequest(modelId.value)
    if (res.success) {
      ElMessage.success(res.message || t('models.requestSuccess'))
      // 优先使用 data 字段，如果没有则使用 response 字段
      if (res.data) {
        testResponse.value = res.data
      } else if (res.response) {
        testResponse.value = res.response
      }
    } else {
      ElMessage.error(res.message || t('models.requestFailed'))
    }
  } catch (e) {
    ElMessage.error(e.message || t('models.requestFailed'))
  } finally {
    testingRequest.value = false
  }
}

async function handleDebug() {
  if (!form.id || !debugMessage.value.trim()) {
    ElMessage.warning(t('models.enterMessage'))
    return
  }
  
  debugging.value = true
  debugResponse.value = ''
  
  try {
    const response = await debugChat(form.id, debugMessage.value)
    
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}: ${response.statusText}`)
    }
    
    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() || '' // Keep incomplete line in buffer
      
      for (const line of lines) {
        if (line.startsWith('data: ')) {
          const data = line.slice(6)
          if (data === '{"done":true}') continue
          
          try {
            const chunk = JSON.parse(data)
            if (chunk.content) {
              debugResponse.value += chunk.content
            }
            if (chunk.done) {
              break
            }
          } catch (e) {
            console.warn('Failed to parse chunk:', e)
          }
        }
      }
    }
    
    // Process remaining buffer
    if (buffer.startsWith('data: ')) {
      const data = buffer.slice(6)
      if (data !== '{"done":true}') {
        try {
          const chunk = JSON.parse(data)
          if (chunk.content) {
            debugResponse.value += chunk.content
          }
        } catch (e) {
          // Ignore parse errors
        }
      }
    }
    
    ElMessage.success(t('models.debugSuccess'))
  } catch (e) {
    ElMessage.error(e.message || t('models.debugFailed'))
    debugResponse.value = `Error: ${e.message}`
  } finally {
    debugging.value = false
  }
}

function formatResponse(response) {
  if (!response) return ''
  // 如果是对象，格式化为 JSON 字符串
  if (typeof response === 'object') {
    return JSON.stringify(response, null, 2)
  }
  // 如果是字符串，直接返回
  return response
}

function handleCancel() {
  router.push('/models')
}

onMounted(() => {
  loadModel()
  
  // If debug query param is set, focus on debug section
  if (route.query.debug === 'true') {
    setTimeout(() => {
      const debugInput = document.querySelector('.debug-section textarea')
      if (debugInput) {
        debugInput.focus()
      }
    }, 100)
  }
})
</script>

<style scoped>
.model-edit-container {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.debug-section {
  margin-top: 20px;
}

.debug-response {
  margin-top: 20px;
}

.response-content {
  padding: 12px;
  background-color: #f5f7fa;
  border-radius: 4px;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 400px;
  overflow-y: auto;
}

.test-response-card {
  width: 100%;
}
</style>

