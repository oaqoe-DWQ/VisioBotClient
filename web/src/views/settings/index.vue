<template>
  <div class="settings-container">
    <!-- Executor Connection -->
    <el-card>
      <template #header>
        <span>{{ t('settings.executorConnection') }}</span>
      </template>
      
      <el-form :model="connectionForm" label-width="120px">
        <el-form-item :label="t('common.port')">
          <el-input-number v-model="connectionForm.port" :min="1024" :max="65535" />
        </el-form-item>
        <el-form-item :label="t('common.token')">
          <el-input v-model="connectionForm.token" show-password />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="connect" :loading="connecting">
            {{ t('settings.connect') }}
          </el-button>
          <el-button @click="checkHealth">
            {{ t('settings.checkHealth') }}
          </el-button>
          <el-button v-if="executorStore.connected" type="danger" @click="disconnect">
            {{ t('settings.disconnect') }}
          </el-button>
          <el-button v-if="executorStore.port" type="warning" @click="clearConnection">
            {{ t('settings.clearConnection') }}
          </el-button>
        </el-form-item>
      </el-form>
      
      <el-divider />
      
      <el-descriptions :title="t('settings.currentConnection')" :column="1">
        <el-descriptions-item :label="t('common.status')">
          <el-tag :type="executorStore.connected ? 'success' : 'danger'">
            {{ executorStore.connected ? t('common.connected') : t('common.disconnected') }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item :label="t('common.port')">
          {{ executorStore.port || '-' }}
        </el-descriptions-item>
        <el-descriptions-item :label="t('settings.baseUrl')">
          {{ executorStore.baseUrl || '-' }}
        </el-descriptions-item>
      </el-descriptions>
    </el-card>

    <!-- Environment Configuration -->
    <el-card class="config-card">
      <template #header>
        <span>{{ t('settings.environmentConfiguration') }}</span>
      </template>
      
      <el-form :model="adbForm" label-width="140px">
        <el-form-item :label="t('settings.adbPath')">
          <div style="display: flex; width: 100%; gap: 10px;">
            <el-input v-model="adbForm.path" :placeholder="t('settings.adbPathPlaceholder')" />
            <el-button @click="checkADBEnv">
              {{ t('settings.checkADBPath') }}
            </el-button>
          </div>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="saveADBConfig">
            {{ t('settings.saveADBConfig') }}
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- Model Configuration -->
    <el-card class="config-card">
      <template #header>
        <div class="card-header">
          <span>{{ t('settings.modelConfiguration') }}</span>
          <el-tag v-if="settingsStore.isModelConfigured" type="success" size="small">{{ t('settings.configured') }}</el-tag>
          <el-tag v-else type="warning" size="small">{{ t('settings.notConfigured') }}</el-tag>
        </div>
      </template>
      
      <el-form :model="modelForm" label-width="140px">
        <el-form-item :label="t('settings.provider')">
          <el-select v-model="modelForm.llmProvider">
            <el-option :label="t('settings.openaiCompatible')" value="openai" />
            <el-option :label="t('settings.volcArk')" value="volc-ark" />
          </el-select>
        </el-form-item>

        <el-form-item v-if="modelForm.llmProvider === 'openai'" :label="t('settings.baseUrl')">
          <el-input v-model="modelForm.vlmBaseUrl" :placeholder="t('settings.baseUrlPlaceholder')" />
        </el-form-item>
        <el-form-item v-if="modelForm.llmProvider === 'openai'" :label="t('settings.apiKey')">
          <el-input v-model="modelForm.vlmApiKey" show-password :placeholder="t('settings.apiKeyPlaceholder')" />
        </el-form-item>

        <template v-if="modelForm.llmProvider === 'volc-ark'">
          <el-form-item :label="t('settings.arkEndpoint')">
            <el-input v-model="modelForm.volcEndpoint" :placeholder="t('settings.arkEndpointPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('settings.region')">
            <el-input v-model="modelForm.volcRegion" :placeholder="t('settings.regionPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('settings.accessKey')">
            <el-input v-model="modelForm.volcAccessKey" :placeholder="t('settings.accessKeyPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('settings.secretKey')">
            <el-input v-model="modelForm.volcSecretKey" show-password :placeholder="t('settings.secretKeyPlaceholder')" />
          </el-form-item>
        </template>

        <el-form-item :label="t('settings.modelName')">
          <el-input v-model="modelForm.vlmModelName" :placeholder="t('settings.modelNamePlaceholder')" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="saveModelConfig">
            {{ t('settings.saveModelConfig') }}
          </el-button>
          <el-button @click="testModel" :loading="testingModel">
            {{ t('settings.testConnection') }}
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- Qiniu Cloud Configuration -->
    <el-card class="config-card">
      <template #header>
        <span>{{ t('settings.qiniuConfiguration') }}</span>
      </template>
      
      <el-form :model="qiniuForm" label-width="140px">
        <el-form-item :label="t('settings.zone')">
          <el-select v-model="qiniuForm.zone">
            <el-option label="华东" value="ZoneHuadong" />
            <el-option label="华北" value="ZoneHuabei" />
            <el-option label="华南" value="ZoneHuanan" />
            <el-option label="北美" value="ZoneBeimei" />
            <el-option label="新加坡" value="ZoneXinjiapo" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('settings.bucket')">
          <el-input v-model="qiniuForm.bucket" :placeholder="t('settings.qiniuBucketPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('settings.imgPath')">
          <el-input v-model="qiniuForm.imgPath" :placeholder="t('settings.qiniuImgPathPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('settings.accessKey')">
          <el-input v-model="qiniuForm.accessKey" show-password :placeholder="t('settings.accessKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('settings.secretKey')">
          <el-input v-model="qiniuForm.secretKey" show-password :placeholder="t('settings.secretKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('settings.folder')">
          <el-input v-model="qiniuForm.folder" :placeholder="t('settings.qiniuFolderPlaceholder')" />
          <span class="form-hint">{{ t('settings.qiniuFolderPlaceholder') }}</span>
        </el-form-item>
        <el-form-item :label="t('settings.expireDays')">
          <el-input-number v-model="qiniuForm.expireDays" :min="0" :max="365" />
          <span class="form-hint">{{ t('settings.expireDaysHint') }}</span>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="qiniuForm.useHttps">{{ t('settings.useHttps') }}</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="qiniuForm.useCdnDomains">{{ t('settings.useCdnDomains') }}</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="saveQiniuConfig">
            {{ t('settings.saveQiniuConfig') }}
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- Execution Configuration -->
    <el-card class="config-card">
      <template #header>
        <span>{{ t('settings.executionConfiguration') }}</span>
      </template>
      
      <el-form :model="executionForm" label-width="120px">
        <el-form-item :label="t('common.maxSteps')">
          <el-input-number v-model="executionForm.maxSteps" :min="1" :max="500" />
          <span class="form-hint">{{ t('settings.maximumStepsPerTask') }}</span>
        </el-form-item>
        <el-form-item :label="t('settings.timeout')">
          <el-input-number v-model="executionForm.timeout" :min="30" :max="3600" :step="30" />
          <span class="form-hint">{{ t('settings.seconds') }}</span>
        </el-form-item>
        <el-form-item :label="t('settings.loopInterval')">
          <el-input-number v-model="executionForm.loopInterval" :min="100" :max="5000" :step="100" />
          <span class="form-hint">{{ t('settings.millisecondsBetweenSteps') }}</span>
        </el-form-item>
        <el-form-item :label="t('common.language')">
          <el-select v-model="executionForm.language" @change="handleLanguageChange">
            <el-option :label="t('common.chinese')" value="cn" />
            <el-option :label="t('common.english')" value="en" />
          </el-select>
          <span class="form-hint">{{ t('settings.systemPromptLanguage') }}</span>
        </el-form-item>
        <el-form-item :label="t('settings.driverType')">
          <el-select v-model="executionForm.defaultDriverType">
            <el-option :label="t('settings.auto')" value="auto" />
            <el-option :label="t('settings.adb')" value="adb" />
            <el-option :label="t('settings.uia2')" value="uia2" />
          </el-select>
          <span class="form-hint">{{ t('settings.defaultDriverForActions') }}</span>
        </el-form-item>
        <el-form-item label="MCP">
          <el-switch v-model="executionForm.useMcp" />
          <span class="form-hint">开启后 UI 操作走 MCP（legacy）；关闭则 direct（推荐）</span>
        </el-form-item>
        <el-form-item label="流式输出">
          <el-switch v-model="executionForm.stream" />
          <span class="form-hint">开启后使用流式输出（streaming），实时显示模型响应；关闭则等待完整响应</span>
        </el-form-item>
        <el-form-item label="执行引擎">
          <el-select v-model="executionForm.runnerType">
            <el-option label="ADB（推荐）" value="adb" />
            <el-option label="HttpRunner" value="httprunner" />
          </el-select>
          <span class="form-hint">ADB：直接使用ADB命令执行，更轻量快速；HttpRunner：使用httprunner框架，支持测试用例导出</span>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="saveExecutionConfig">
            {{ t('settings.saveExecutionConfig') }}
          </el-button>
          <el-button @click="resetToDefaults">
            {{ t('settings.resetToDefaults') }}
          </el-button>
        </el-form-item>
      </el-form>
    </el-card>
    
    <!-- About -->
    <el-card class="config-card">
      <template #header>
        <span>{{ t('common.about') }}</span>
      </template>
      <p><strong>{{ t('app.title') }}</strong> - {{ t('settings.subtitle') }}</p>
      <p>{{ t('common.version') }}: {{ settingsStore.version }}</p>
      <p>
        <el-link type="primary" href="https://github.com/lingcetech/VisioBotClient" target="_blank">
          {{ t('settings.githubRepository') }}
        </el-link>
      </p>
    </el-card>
  </div>
</template>

<script setup>
import { reactive, ref, onMounted, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/dist/locale/zh-cn.mjs'
import en from 'element-plus/dist/locale/en.mjs'
import { useExecutorStore } from '@/stores/executor'
import { useSettingsStore } from '@/stores/settings'

const { t, locale } = useI18n()

const executorStore = useExecutorStore()
const settingsStore = useSettingsStore()

const connecting = ref(false)
const testingModel = ref(false)

// Connection form
const connectionForm = reactive({
  port: executorStore.port || 0,
  token: executorStore.token || ''
})

// Environment configuration form
const adbForm = reactive({
  path: settingsStore.adbPath
})

// Model configuration form
const modelForm = reactive({
  llmProvider: settingsStore.llmProvider,
  vlmBaseUrl: settingsStore.vlmBaseUrl,
  vlmApiKey: settingsStore.vlmApiKey,
  vlmModelName: settingsStore.vlmModelName,
  volcEndpoint: settingsStore.volcEndpoint,
  volcRegion: settingsStore.volcRegion,
  volcAccessKey: settingsStore.volcAccessKey,
  volcSecretKey: settingsStore.volcSecretKey,
})

// Execution configuration form
const executionForm = reactive({
  maxSteps: settingsStore.maxSteps,
  timeout: settingsStore.timeout,
  loopInterval: settingsStore.loopInterval,
  language: settingsStore.language,
  defaultDriverType: settingsStore.defaultDriverType,
  useMcp: settingsStore.useMcp,
  stream: settingsStore.stream,
  runnerType: settingsStore.runnerType,
})

// Qiniu configuration form
const qiniuForm = reactive({
  zone: settingsStore.qiniuZone,
  bucket: settingsStore.qiniuBucket,
  imgPath: settingsStore.qiniuImgPath,
  useHttps: settingsStore.qiniuUseHttps,
  accessKey: settingsStore.qiniuAccessKey,
  secretKey: settingsStore.qiniuSecretKey,
  useCdnDomains: settingsStore.qiniuUseCdnDomains,
  folder: settingsStore.qiniuFolder,
  expireDays: settingsStore.qiniuExpireDays,
})

async function connect() {
  if (!connectionForm.port || !connectionForm.token) {
    ElMessage.warning(t('settings.enterPortAndToken'))
    return
  }
  
  connecting.value = true
  executorStore.setConnection(connectionForm.port, connectionForm.token)
  
  const ok = await executorStore.checkHealth()
  connecting.value = false
  
  if (ok) {
    ElMessage.success(t('settings.connectedSuccessfully'))
  } else {
    ElMessage.error(t('settings.connectFailed'))
  }
}

async function saveADBConfig() {
  try {
    await settingsStore.updateADBConfig(adbForm.path)
    ElMessage.success(t('settings.adbConfigSaved'))
  } catch (e) {
    ElMessage.error(t('settings.adbPathInvalid'))
  }
}

async function checkADBEnv() {
  try {
    const path = await settingsStore.getADBEnvPath()
    if (path) {
      adbForm.path = path
      ElMessage.success(t('common.success') + ': ' + path)
    } else {
      ElMessage.warning(t('settings.adbPathInvalid'))
    }
  } catch (e) {
    ElMessage.error(t('common.error'))
  }
}

async function checkHealth() {
  const ok = await executorStore.checkHealth()
  if (ok) {
    ElMessage.success(t('settings.executorHealthy'))
  } else {
    ElMessage.error(t('settings.executorNotResponding'))
  }
}

function disconnect() {
  executorStore.disconnect()
  connectionForm.port = 0
  connectionForm.token = ''
  ElMessage.success(t('settings.disconnected'))
}

function clearConnection() {
  executorStore.clearConnection()
  connectionForm.port = 0
  connectionForm.token = ''
  ElMessage.success(t('settings.connectionCleared'))
}

function saveModelConfig() {
  settingsStore.updateModelConfig({
    llmProvider: modelForm.llmProvider,
    vlmBaseUrl: modelForm.vlmBaseUrl,
    vlmApiKey: modelForm.vlmApiKey,
    vlmModelName: modelForm.vlmModelName,
    volcEndpoint: modelForm.volcEndpoint,
    volcRegion: modelForm.volcRegion,
    volcAccessKey: modelForm.volcAccessKey,
    volcSecretKey: modelForm.volcSecretKey,
  })
  ElMessage.success(t('settings.modelConfigSaved'))
}

async function testModel() {
  testingModel.value = true
  try {
    if (modelForm.llmProvider === 'openai') {
      if (!modelForm.vlmBaseUrl) {
        ElMessage.warning(t('settings.baseUrl') + ' ' + t('common.error'))
        testingModel.value = false
        return
      }
      const response = await fetch(`${modelForm.vlmBaseUrl}/models`, {
        headers: modelForm.vlmApiKey ? { 'Authorization': `Bearer ${modelForm.vlmApiKey}` } : {}
      })
      if (response.ok) {
        ElMessage.success(t('settings.openaiApiAccessible'))
      } else {
        ElMessage.error(`${t('settings.modelApiError')}: ${response.status}`)
      }
    } else {
      if (!modelForm.volcEndpoint || !modelForm.volcAccessKey || !modelForm.volcSecretKey) {
        ElMessage.warning(t('settings.fillVolcArkFields'))
        testingModel.value = false
        return
      }
      // Lightweight connectivity check: HEAD the endpoint (no sign)
      const resp = await fetch(modelForm.volcEndpoint, { method: 'HEAD' })
      if (resp.ok) {
        ElMessage.success(t('settings.volcArkEndpointReachable'))
      } else {
        ElMessage.error(`${t('settings.volcArkEndpointError')}: ${resp.status}`)
      }
    }
  } catch (e) {
    ElMessage.error(t('settings.modelApiConnectFailed'))
  } finally {
    testingModel.value = false
  }
}

function saveExecutionConfig() {
  settingsStore.updateExecutionConfig({
    maxSteps: executionForm.maxSteps,
    timeout: executionForm.timeout,
    loopInterval: executionForm.loopInterval,
    language: executionForm.language,
    useMcp: executionForm.useMcp,
    stream: executionForm.stream,
    runnerType: executionForm.runnerType,
  })
  settingsStore.updateDriverConfig({
    defaultDriverType: executionForm.defaultDriverType,
  })
  ElMessage.success(t('settings.executionConfigSaved'))
}

function handleLanguageChange(value) {
  // Update i18n locale
  const newLocale = value === 'cn' ? 'zh-CN' : 'en'
  setLocale(newLocale)
  locale.value = newLocale
  
  // Update Element Plus locale
  const elementLocale = newLocale === 'en' ? en : zhCn
  ElementPlus.locale(elementLocale)
  
  // Reload page to apply Element Plus locale changes
  setTimeout(() => {
    window.location.reload()
  }, 500)
}

async function saveQiniuConfig() {
  try {
    await settingsStore.updateQiniuConfig({
      qiniuZone: qiniuForm.zone,
      qiniuBucket: qiniuForm.bucket,
      qiniuImgPath: qiniuForm.imgPath,
      qiniuUseHttps: qiniuForm.useHttps,
      qiniuAccessKey: qiniuForm.accessKey,
      qiniuSecretKey: qiniuForm.secretKey,
      qiniuUseCdnDomains: qiniuForm.useCdnDomains,
      qiniuFolder: qiniuForm.folder,
      qiniuExpireDays: qiniuForm.expireDays,
    })
    ElMessage.success(t('settings.qiniuConfigSaved'))
  } catch (e) {
    ElMessage.error(t('settings.qiniuConfigSaveFailed') || 'Failed to save Qiniu configuration')
    console.error('Failed to save Qiniu config:', e)
  }
}

function resetToDefaults() {
  settingsStore.resetToDefaults()
  // Sync form values
  modelForm.llmProvider = settingsStore.llmProvider
  modelForm.vlmBaseUrl = settingsStore.vlmBaseUrl
  modelForm.vlmApiKey = settingsStore.vlmApiKey
  modelForm.vlmModelName = settingsStore.vlmModelName
  modelForm.volcEndpoint = settingsStore.volcEndpoint
  modelForm.volcRegion = settingsStore.volcRegion
  modelForm.volcAccessKey = settingsStore.volcAccessKey
  modelForm.volcSecretKey = settingsStore.volcSecretKey
  executionForm.maxSteps = settingsStore.maxSteps
  executionForm.timeout = settingsStore.timeout
  executionForm.loopInterval = settingsStore.loopInterval
  executionForm.language = settingsStore.language
  executionForm.defaultDriverType = settingsStore.defaultDriverType
  executionForm.useMcp = settingsStore.useMcp
  executionForm.stream = settingsStore.stream
  executionForm.runnerType = settingsStore.runnerType
  qiniuForm.zone = settingsStore.qiniuZone
  qiniuForm.bucket = settingsStore.qiniuBucket
  qiniuForm.imgPath = settingsStore.qiniuImgPath
  qiniuForm.useHttps = settingsStore.qiniuUseHttps
  qiniuForm.accessKey = settingsStore.qiniuAccessKey
  qiniuForm.secretKey = settingsStore.qiniuSecretKey
  qiniuForm.useCdnDomains = settingsStore.qiniuUseCdnDomains
  qiniuForm.folder = settingsStore.qiniuFolder
  qiniuForm.expireDays = settingsStore.qiniuExpireDays
  ElMessage.success(t('settings.settingsReset'))
}

// Sync connection form with store (for when store is loaded from localStorage)
watch(() => executorStore.port, (newPort) => {
  if (newPort && newPort !== connectionForm.port) {
    connectionForm.port = newPort
  }
})

watch(() => executorStore.token, (newToken) => {
  if (newToken !== connectionForm.token) {
    connectionForm.token = newToken
  }
})

// Watch for connection status and load Qiniu/System config when connected
watch(() => executorStore.connected, async (connected) => {
  if (connected) {
    try {
      await settingsStore.loadSystemConfig()
      adbForm.path = settingsStore.adbPath
      
      await settingsStore.loadQiniuConfig()
      // Sync form with loaded config
      qiniuForm.zone = settingsStore.qiniuZone
      qiniuForm.bucket = settingsStore.qiniuBucket
      qiniuForm.imgPath = settingsStore.qiniuImgPath
      qiniuForm.useHttps = settingsStore.qiniuUseHttps
      qiniuForm.accessKey = settingsStore.qiniuAccessKey
      qiniuForm.secretKey = settingsStore.qiniuSecretKey
      qiniuForm.useCdnDomains = settingsStore.qiniuUseCdnDomains
      qiniuForm.folder = settingsStore.qiniuFolder
      qiniuForm.expireDays = settingsStore.qiniuExpireDays
    } catch (e) {
      console.error('Failed to load Qiniu config:', e)
    }
  }
})

watch(() => settingsStore.adbPath, (newPath) => {
  if (newPath !== adbForm.path) {
    adbForm.path = newPath
  }
})

// On mount, sync form with store (in case store was loaded from localStorage before form initialization)
onMounted(async () => {
  if (executorStore.port) {
    connectionForm.port = executorStore.port
  }
  if (executorStore.token) {
    connectionForm.token = executorStore.token
  }
  
  // Load Qiniu/System configuration from backend
  if (executorStore.connected) {
    try {
      await settingsStore.loadSystemConfig()
      adbForm.path = settingsStore.adbPath
      
      await settingsStore.loadQiniuConfig()
      // Sync form with loaded config
      qiniuForm.zone = settingsStore.qiniuZone
      qiniuForm.bucket = settingsStore.qiniuBucket
      qiniuForm.imgPath = settingsStore.qiniuImgPath
      qiniuForm.useHttps = settingsStore.qiniuUseHttps
      qiniuForm.accessKey = settingsStore.qiniuAccessKey
      qiniuForm.secretKey = settingsStore.qiniuSecretKey
      qiniuForm.useCdnDomains = settingsStore.qiniuUseCdnDomains
      qiniuForm.folder = settingsStore.qiniuFolder
      qiniuForm.expireDays = settingsStore.qiniuExpireDays
    } catch (e) {
      console.error('Failed to load Qiniu config:', e)
    }
  }
})
</script>

<style scoped>
.settings-container {
  padding: 20px;
  max-width: 800px;
}

.config-card {
  margin-top: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.form-hint {
  margin-left: 12px;
  font-size: 12px;
  color: #909399;
}
</style>
