import { createI18n } from 'vue-i18n'
import zhCN from './locales/zh-CN.js'
import en from './locales/en.js'

// 支持的语言列表
const supportedLocales = ['zh-CN', 'en']

// 检测系统语言
const getSystemLocale = () => {
  try {
    // 获取浏览器语言
    const browserLang = navigator.language || navigator.userLanguage
    // 检查是否完全匹配
    if (supportedLocales.includes(browserLang)) {
      return browserLang
    }
    // 检查语言前缀（例如 zh-TW -> zh-CN, en-US -> en）
    const langPrefix = browserLang.split('-')[0]
    if (langPrefix === 'zh') {
      return 'zh-CN'
    }
    if (langPrefix === 'en') {
      return 'en'
    }
  } catch (e) {
    // 忽略错误
  }
  // 默认返回中文
  return 'zh-CN'
}

// 从 localStorage 读取语言设置，如果没有则使用系统语言，最后默认中文
const getSavedLocale = () => {
  const saved = localStorage.getItem('locale')
  if (saved && supportedLocales.includes(saved)) return saved
  // 如果没有保存的语言设置，检查设置中的语言配置
  try {
    const settings = localStorage.getItem('visiobot_settings')
    if (settings) {
      const parsed = JSON.parse(settings)
      if (parsed.language === 'cn') return 'zh-CN'
      if (parsed.language === 'en') return 'en'
    }
  } catch (e) {
    // 忽略错误
  }
  // 使用系统语言，如果系统语言不支持则默认中文
  return getSystemLocale()
}

const savedLocale = getSavedLocale()

const i18n = createI18n({
  legacy: false, // 使用 Composition API 模式
  locale: savedLocale,
  fallbackLocale: 'zh-CN',
  messages: {
    'zh-CN': zhCN,
    'en': en
  }
})

// 导出切换语言的函数
export function setLocale(locale) {
  i18n.global.locale.value = locale
  localStorage.setItem('locale', locale)
}

export default i18n

