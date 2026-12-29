import { createI18n } from 'vue-i18n'
import enUS from './en-US'
import viVN from './vi-VN'

const SUPPORTED_LOCALES = new Set(['en-US', 'vi-VN'])

// Read saved language from localStorage; default to en-US (only en-US and vi-VN are supported).
const getStoredLanguage = (): string => {
  const stored = localStorage.getItem('language')
  if (stored && SUPPORTED_LOCALES.has(stored)) return stored

  if (stored) {
    localStorage.setItem('language', 'en-US')
    return 'en-US'
  }

  const browserLang = navigator.language.toLowerCase()
  if (browserLang.startsWith('vi')) return 'vi-VN'
  return 'en-US'
}

const i18n = createI18n({
  legacy: false,
  locale: getStoredLanguage(),
  fallbackLocale: 'en-US',
  messages: {
    'en-US': enUS,
    'vi-VN': viVN
  }
})

export default i18n

export const setLanguage = (lang: string) => {
  const normalized = SUPPORTED_LOCALES.has(lang) ? lang : 'en-US'
  i18n.global.locale.value = normalized as any
  localStorage.setItem('language', normalized)
}

export const getCurrentLanguage = () => {
  return i18n.global.locale.value
}
