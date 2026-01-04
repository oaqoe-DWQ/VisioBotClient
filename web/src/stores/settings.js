import { defineStore } from 'pinia'
import { ref, computed, watch } from 'vue'
import { getQiniuConfig, updateQiniuConfig as updateQiniuConfigAPI } from '@/api/qiniu'
import { getSystemInfo, updateADBConfig as updateADBConfigAPI, getADBEnvPath as getADBEnvPathAPI } from '@/api/system'

const STORAGE_KEY = 'visiobot_settings'

// Default settings
const defaultSettings = {
  // Model Configuration
  llmProvider: 'openai', // openai | volc-ark
  vlmBaseUrl: 'https://api.openai.com/v1',
  vlmApiKey: '',
  vlmModelName: 'gpt-4o-mini',
  volcEndpoint: 'https://ark.cn-beijing.volces.com/api/v3',
  volcRegion: 'cn-beijing',
  volcAccessKey: '',
  volcSecretKey: '',

  // Execution Configuration
  maxSteps: 50,
  timeout: 300,
  loopInterval: 500,
  language: 'cn',

  // Driver Configuration
  defaultDriverType: 'auto', // auto, adb, uia2

  // Execution Engine Configuration
  // false = direct execution (bypass MCP protocol layer)
  // true  = execute via MCP (legacy)
  useMcp: false,

  // Stream Configuration
  // false = non-streaming output (default)
  // true  = streaming output
  stream: false,

  // Runner Configuration
  // "adb" = use ADB direct execution (default, recommended)
  // "httprunner" = use httprunner framework
  runnerType: 'adb',

  // Qiniu Configuration
  qiniuZone: 'ZoneHuadong',
  qiniuBucket: '',
  qiniuImgPath: '',
  qiniuUseHttps: false,
  qiniuAccessKey: '',
  qiniuSecretKey: '',
  qiniuUseCdnDomains: false,
  qiniuFolder: '',
  qiniuExpireDays: 0, // 0 = no expiration

  // System Configuration
  adbPath: '',
  version: '0.1.0',
}

export const useSettingsStore = defineStore('settings', () => {
  // Load from localStorage or use defaults
  const loadSettings = () => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY)
      if (saved) {
        return { ...defaultSettings, ...JSON.parse(saved) }
      }
    } catch (e) {
      console.error('Failed to load settings:', e)
    }
    return { ...defaultSettings }
  }

  // State
  const settings = ref(loadSettings())

  // Computed getters
  const llmProvider = computed(() => settings.value.llmProvider)
  const vlmBaseUrl = computed(() => settings.value.vlmBaseUrl)
  const vlmApiKey = computed(() => settings.value.vlmApiKey)
  const vlmModelName = computed(() => settings.value.vlmModelName)
  const volcEndpoint = computed(() => settings.value.volcEndpoint)
  const volcRegion = computed(() => settings.value.volcRegion)
  const volcAccessKey = computed(() => settings.value.volcAccessKey)
  const volcSecretKey = computed(() => settings.value.volcSecretKey)
  const maxSteps = computed(() => settings.value.maxSteps)
  const timeout = computed(() => settings.value.timeout)
  const loopInterval = computed(() => settings.value.loopInterval)
  const language = computed(() => settings.value.language)
  const defaultDriverType = computed(() => settings.value.defaultDriverType)
  const useMcp = computed(() => settings.value.useMcp)
  const stream = computed(() => settings.value.stream)
  const runnerType = computed(() => settings.value.runnerType)
  const qiniuZone = computed(() => settings.value.qiniuZone)
  const qiniuBucket = computed(() => settings.value.qiniuBucket)
  const qiniuImgPath = computed(() => settings.value.qiniuImgPath)
  const qiniuUseHttps = computed(() => settings.value.qiniuUseHttps)
  const qiniuAccessKey = computed(() => settings.value.qiniuAccessKey)
  const qiniuSecretKey = computed(() => settings.value.qiniuSecretKey)
  const qiniuUseCdnDomains = computed(() => settings.value.qiniuUseCdnDomains)
  const qiniuFolder = computed(() => settings.value.qiniuFolder)
  const qiniuExpireDays = computed(() => settings.value.qiniuExpireDays)
  const adbPath = computed(() => settings.value.adbPath)
  const version = computed(() => settings.value.version)

  // Check if model is configured
  const isModelConfigured = computed(() => {
    return settings.value.vlmBaseUrl && settings.value.vlmModelName
  })

  // Actions
  function updateSettings(newSettings) {
    settings.value = { ...settings.value, ...newSettings }
  }

  function updateModelConfig(config) {
    if (config.llmProvider !== undefined) settings.value.llmProvider = config.llmProvider
    if (config.vlmBaseUrl !== undefined) settings.value.vlmBaseUrl = config.vlmBaseUrl
    if (config.vlmApiKey !== undefined) settings.value.vlmApiKey = config.vlmApiKey
    if (config.vlmModelName !== undefined) settings.value.vlmModelName = config.vlmModelName
    if (config.volcEndpoint !== undefined) settings.value.volcEndpoint = config.volcEndpoint
    if (config.volcRegion !== undefined) settings.value.volcRegion = config.volcRegion
    if (config.volcAccessKey !== undefined) settings.value.volcAccessKey = config.volcAccessKey
    if (config.volcSecretKey !== undefined) settings.value.volcSecretKey = config.volcSecretKey
  }

  function updateExecutionConfig(config) {
    if (config.maxSteps !== undefined) settings.value.maxSteps = config.maxSteps
    if (config.timeout !== undefined) settings.value.timeout = config.timeout
    if (config.loopInterval !== undefined) settings.value.loopInterval = config.loopInterval
    if (config.language !== undefined) settings.value.language = config.language
    if (config.useMcp !== undefined) settings.value.useMcp = config.useMcp
    if (config.stream !== undefined) settings.value.stream = config.stream
    if (config.runnerType !== undefined) settings.value.runnerType = config.runnerType
  }

  function updateDriverConfig(config) {
    if (config.defaultDriverType !== undefined) settings.value.defaultDriverType = config.defaultDriverType
  }

  // Load Qiniu configuration from backend
  async function loadQiniuConfig() {
    try {
      const response = await getQiniuConfig()
      if (response && response.config) {
        const config = response.config
        settings.value.qiniuZone = config.zone || defaultSettings.qiniuZone
        settings.value.qiniuBucket = config.bucket || ''
        settings.value.qiniuImgPath = config.img_path || ''
        settings.value.qiniuUseHttps = config.use_https || false
        settings.value.qiniuAccessKey = config.access_key || ''
        settings.value.qiniuSecretKey = config.secret_key || ''
        settings.value.qiniuUseCdnDomains = config.use_cdn_domains || false
        settings.value.qiniuFolder = config.folder || ''
        settings.value.qiniuExpireDays = config.expire_days || 0
      }
    } catch (e) {
      console.error('Failed to load Qiniu config from backend:', e)
      // Keep default values on error
    }
  }

  // Load System configuration (version, ADB path)
  async function loadSystemConfig() {
    try {
      const response = await getSystemInfo()
      if (response) {
        settings.value.version = response.version || defaultSettings.version
        settings.value.adbPath = response.adb_path || ''
      }
    } catch (e) {
      console.error('Failed to load system config from backend:', e)
    }
  }

  // Update version from health/system endpoints
  function setVersion(versionValue) {
    if (versionValue) {
      settings.value.version = versionValue
    }
  }

  // Update ADB configuration
  async function updateADBConfig(path) {
    try {
      await updateADBConfigAPI(path)
      settings.value.adbPath = path
    } catch (e) {
      console.error('Failed to update ADB config:', e)
      throw e
    }
  }

  // Get ADB path from environment
  async function getADBEnvPath() {
    try {
      const response = await getADBEnvPathAPI()
      return response.path
    } catch (e) {
      console.error('Failed to get ADB env path:', e)
      throw e
    }
  }

  // Update Qiniu configuration (saves to backend)
  async function updateQiniuConfig(config) {
    // Update local state first
    if (config.qiniuZone !== undefined) settings.value.qiniuZone = config.qiniuZone
    if (config.qiniuBucket !== undefined) settings.value.qiniuBucket = config.qiniuBucket
    if (config.qiniuImgPath !== undefined) settings.value.qiniuImgPath = config.qiniuImgPath
    if (config.qiniuUseHttps !== undefined) settings.value.qiniuUseHttps = config.qiniuUseHttps
    if (config.qiniuAccessKey !== undefined) settings.value.qiniuAccessKey = config.qiniuAccessKey
    if (config.qiniuSecretKey !== undefined) settings.value.qiniuSecretKey = config.qiniuSecretKey
    if (config.qiniuUseCdnDomains !== undefined) settings.value.qiniuUseCdnDomains = config.qiniuUseCdnDomains
    if (config.qiniuFolder !== undefined) settings.value.qiniuFolder = config.qiniuFolder
    if (config.qiniuExpireDays !== undefined) settings.value.qiniuExpireDays = config.qiniuExpireDays

    // Save to backend
    // Always send all fields, including empty strings for optional fields
    try {
      const backendConfig = {
        zone: settings.value.qiniuZone || 'ZoneHuadong',
        bucket: settings.value.qiniuBucket || '',
        img_path: settings.value.qiniuImgPath || '', // Can be empty
        access_key: settings.value.qiniuAccessKey || '',
        secret_key: settings.value.qiniuSecretKey || '',
        use_https: settings.value.qiniuUseHttps,
        use_cdn_domains: settings.value.qiniuUseCdnDomains,
        folder: settings.value.qiniuFolder || '', // Can be empty
        expire_days: settings.value.qiniuExpireDays || 0,
      }
      await updateQiniuConfigAPI(backendConfig)
    } catch (e) {
      console.error('Failed to save Qiniu config to backend:', e)
      throw e
    }
  }

  function resetToDefaults() {
    settings.value = { ...defaultSettings }
  }

    // Watch for changes and persist to localStorage (excluding Qiniu and System config which is stored in backend)
  watch(
    () => {
      // Create a copy without Qiniu config and System config for localStorage
      const { 
        qiniuZone, qiniuBucket, qiniuImgPath, qiniuUseHttps, qiniuAccessKey, qiniuSecretKey, qiniuUseCdnDomains, qiniuFolder, qiniuExpireDays,
        adbPath, version,
        ...rest 
      } = settings.value
      return rest
    },
    (nonQiniuSettings) => {
      try {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(nonQiniuSettings))
      } catch (e) {
        console.error('Failed to save settings:', e)
      }
    },
    { deep: true }
  )

  // Export settings for API requests
  function getModelConfig() {
    return {
      provider: settings.value.llmProvider,
      base_url: settings.value.vlmBaseUrl,
      api_key: settings.value.vlmApiKey,
      model: settings.value.vlmModelName,
      volc_endpoint: settings.value.volcEndpoint,
      volc_region: settings.value.volcRegion,
      volc_access_key: settings.value.volcAccessKey,
      volc_secret_key: settings.value.volcSecretKey,
    }
  }

  function getExecutionConfig() {
    return {
      max_steps: settings.value.maxSteps,
      timeout: settings.value.timeout,
      loop_interval: settings.value.loopInterval,
      language: settings.value.language,
      use_mcp: settings.value.useMcp,
      stream: settings.value.stream,
      runner_type: settings.value.runnerType,
    }
  }

  return {
    // State
    settings,
    
    // Computed
    vlmBaseUrl,
    vlmApiKey,
    vlmModelName,
    llmProvider,
    volcEndpoint,
    volcRegion,
    volcAccessKey,
    volcSecretKey,
    maxSteps,
    timeout,
    loopInterval,
    language,
    defaultDriverType,
    useMcp,
    stream,
    runnerType,
    isModelConfigured,
    qiniuZone,
    qiniuBucket,
    qiniuImgPath,
    qiniuUseHttps,
    qiniuAccessKey,
    qiniuSecretKey,
    qiniuUseCdnDomains,
    qiniuFolder,
    qiniuExpireDays,
    adbPath,
    version,
    
    // Actions
    updateSettings,
    updateModelConfig,
    updateExecutionConfig,
    updateDriverConfig,
    updateQiniuConfig,
    loadQiniuConfig,
    loadSystemConfig,
    updateADBConfig,
    getADBEnvPath,
    resetToDefaults,
    getModelConfig,
    getExecutionConfig,
    setVersion,
  }
})
