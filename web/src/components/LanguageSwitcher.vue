<template>
  <el-dropdown @command="handleCommand">
    <span class="language-switcher">
      <el-icon><Switch /></el-icon>
      <span class="lang-text">{{ currentLangText }}</span>
    </span>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item command="en-US" :disabled="currentLang === 'en-US'">
          🇺🇸 English
        </el-dropdown-item>
        <el-dropdown-item command="vi-VN" :disabled="currentLang === 'vi-VN'">
          🇻🇳 Tiếng Việt
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { setLanguage } from '@/locales'
import { ElMessage, ElMessageBox } from 'element-plus'
import { settingsAPI } from '@/api/settings'

const { locale } = useI18n()

const currentLang = ref(locale.value === 'vi-VN' ? 'vi-VN' : 'en-US')
const loading = ref(false)

const currentLangText = computed(() => {
  return currentLang.value === 'vi-VN' ? 'Tiếng Việt' : 'English'
})

const handleCommand = async (lang: string) => {
  if (loading.value) return

  const isVi = lang === 'vi-VN'
  const confirmMessage = isVi
    ? 'Để đảm bảo chất lượng AI tốt nhất, prompt gửi cho AI ở backend vẫn giữ bằng Tiếng Anh. Tiếp tục chuyển giao diện sang Tiếng Việt?'
    : 'Backend AI prompts remain in English to ensure best generation quality. Switch UI language to English?'

  try {
    await ElMessageBox.confirm(
      confirmMessage,
      isVi ? 'Chuyển ngôn ngữ' : 'Switch Language',
      {
        confirmButtonText: isVi ? 'Xác nhận' : 'Confirm',
        cancelButtonText: isVi ? 'Hủy' : 'Cancel',
        type: 'warning',
        dangerouslyUseHTMLString: false
      }
    )

    loading.value = true

    const res = await settingsAPI.updateLanguage('en')
    setLanguage(lang)
    currentLang.value = lang

    ElMessage.success({
      message: res?.message || (isVi ? 'Đã chuyển sang Tiếng Việt' : 'Language switched to English'),
      duration: 3000
    })
  } catch (error: any) {
    if (error !== 'cancel') {
      console.error('Failed to switch language:', error)
      const errorMessage =
        error?.message ||
        error?.response?.data?.error?.message ||
        (typeof error === 'string' ? error : 'Unknown error')
      ElMessage.error({
        message: isVi ? `Lỗi đổi ngôn ngữ: ${errorMessage}` : `Failed to switch language: ${errorMessage}`,
        duration: 5000
      })
    }
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.language-switcher {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  padding: 8px 12px;
  border-radius: 6px;
  transition: all 0.2s;
}

.language-switcher:hover {
  background-color: rgba(0, 0, 0, 0.05);
}

.lang-text {
  font-size: 14px;
  color: var(--text-primary);
}
</style>
