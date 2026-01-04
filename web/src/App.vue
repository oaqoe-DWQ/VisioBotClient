<script setup>
import { computed } from 'vue'
import { useExecutorStore } from '@/stores/executor'
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import { useSettingsStore } from '@/stores/settings'
import ElementPlus from 'element-plus'
import zhCn from 'element-plus/dist/locale/zh-cn.mjs'
import en from 'element-plus/dist/locale/en.mjs'

const executorStore = useExecutorStore()
const settingsStore = useSettingsStore()
const { t, locale } = useI18n()

const currentLocale = computed({
  get: () => locale.value,
  set: (val) => {
    setLocale(val)
    locale.value = val
    // 更新 Element Plus 语言
    const elementLocale = val === 'en' ? en : zhCn
    ElementPlus.locale(elementLocale)
    // 刷新页面以应用 Element Plus 语言更改
    setTimeout(() => {
      window.location.reload()
    }, 300)
  }
})

const languageOptions = [
  { label: '中文', value: 'zh-CN' },
  { label: 'English', value: 'en' }
]
</script>

<template>
  <el-container class="app-container">
    <el-aside width="200px">
      <el-menu
        router
        :default-active="$route.path"
        class="sidebar-menu"
      >
        <div class="logo">
          <h2>{{ t('app.title') }}</h2>
        </div>
        <el-menu-item index="/">
          <el-icon><HomeFilled /></el-icon>
          <span>{{ t('common.home') }}</span>
        </el-menu-item>
        <el-menu-item index="/devices">
          <el-icon><Monitor /></el-icon>
          <span>{{ t('common.devices') }}</span>
        </el-menu-item>
        <el-menu-item index="/tasks">
          <el-icon><List /></el-icon>
          <span>{{ t('common.tasks') }}</span>
        </el-menu-item>
        <el-menu-item index="/cases">
          <el-icon><Document /></el-icon>
          <span>{{ t('common.cases') }}</span>
        </el-menu-item>
        <el-menu-item index="/suites">
          <el-icon><List /></el-icon>
          <span>{{ t('suites.title') }}</span>
        </el-menu-item>
        <el-menu-item index="/reports">
          <el-icon><DataLine /></el-icon>
          <span>{{ t('common.reports') }}</span>
        </el-menu-item>
        <el-menu-item index="/models">
          <el-icon><Cpu /></el-icon>
          <span>{{ t('models.title') }}</span>
        </el-menu-item>
        <el-menu-item index="/settings">
          <el-icon><Setting /></el-icon>
          <span>{{ t('common.settings') }}</span>
        </el-menu-item>
        
        <div class="status-indicator">
          <el-tag 
            :type="executorStore.connected ? 'success' : 'danger'" 
            size="small"
          >
            {{ executorStore.connected ? t('common.online') : t('common.offline') }}
          </el-tag>
          <div class="app-version">{{ settingsStore.version }}</div>
        </div>
      </el-menu>
    </el-aside>
    
    <el-container>
      <el-header class="app-header">
        <div class="header-right">
          <el-select
            v-model="currentLocale"
            size="small"
            class="language-selector"
            style="width: 120px"
          >
            <el-option
              v-for="option in languageOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </div>
      </el-header>
      
      <el-main>
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<style>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

html, body {
  margin: 0;
  padding: 0;
}

#app {
  width: 100%;
}

.app-container {
  width: 100%;
  height: 100vh;
  overflow: hidden;
}

.sidebar-menu {
  height: 100%;
  border-right: none;
}

.logo {
  padding: 20px;
  text-align: center;
  border-bottom: 1px solid #e6e6e6;
}

.logo h2 {
  color: #409EFF;
  font-size: 18px;
}

.status-indicator {
  position: absolute;
  bottom: 20px;
  left: 50%;
  transform: translateX(-50%);
  text-align: center;
}

.app-version {
  margin-top: 8px;
  font-size: 12px;
  color: #909399;
  /* Prevent version text from wrapping and ensure enough space */
  display: inline-block;
  white-space: nowrap;
  min-width: 48px;
  text-align: center;
}

.el-aside {
  position: relative;
  background: #fff;
  border-right: 1px solid #e6e6e6;
}

.app-header {
  height: 60px;
  background: #fff;
  border-bottom: 1px solid #e6e6e6;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  padding: 0 20px;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.language-selector {
  margin-right: 0;
}

.el-main {
  background: #f5f7fa;
}
</style>
