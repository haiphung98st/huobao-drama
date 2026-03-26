<template>
  <div class="storyboard-generation">
    <el-empty description="Chức năng phân cảnh đang được phát triển" />
  </div>
</template>

<script setup lang="ts">
defineProps<{
  dramaId: string
  episodeId: string
}>()

defineEmits<{
  storyboardGenerated: []
}>()
</script>

<style scoped lang="scss">
.storyboard-generation {
  padding: 24px;
}
</style>
