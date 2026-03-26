<template>
  <div class="script-edit-container">
    <el-page-header @back="goBack" title="Quay lại">
      <template #content>
        <h2>Chỉnh sửa Kịch bản</h2>
      </template>
    </el-page-header>
    <p>Chức năng đang được phát triển...</p>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'

const router = useRouter()

const goBack = () => {
  router.back()
}
</script>

<style scoped>
.script-edit-container {
  padding: 20px;
}
</style>
