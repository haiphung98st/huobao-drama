<template>
  <el-dialog
    v-model="visible"
    :title="$t('scriptUpload.title')"
    width="800px"
    :close-on-click-modal="false"
    @close="handleClose"
  >
    <el-form :model="form" label-width="100px">
      <el-form-item :label="$t('scriptUpload.content')" required>
        <el-input
          v-model="form.script_content"
          type="textarea"
          :rows="15"
          :placeholder="$t('scriptUpload.placeholder')"
          maxlength="50000"
          show-word-limit
        />
          {{ $t('scriptUpload.tip') }}
      </el-form-item>

      <el-form-item :label="$t('scriptUpload.splitOptions')">
        <el-checkbox v-model="form.auto_split">{{ $t('scriptUpload.autoSplit') }}</el-checkbox>
          {{ $t('scriptUpload.autoSplitTip') }}
      </el-form-item>
    </el-form>

    <template v-if="parseResult">
      <el-divider>{{ $t('scriptUpload.parseResult') }}</el-divider>
      
      <div class="parse-result">
        <el-alert
          :title="$t('scriptUpload.parseSuccess')"
          type="success"
          :closable="false"
          show-icon
        >
            {{ $t('scriptUpload.recognizeStatus', { episodes: parseResult.episodes.length, scenes: totalScenes }) }}
        </el-alert>

        <div class="summary-box" v-if="parseResult.summary">
          <h4>{{ $t('scriptUpload.summary') }}</h4>
          <p>{{ parseResult.summary }}</p>
        </div>

        <el-collapse v-model="activeEpisode" accordion>
          <el-collapse-item
            v-for="episode in parseResult.episodes"
            :key="episode.episode_number"
            :title="$t('scriptUpload.episodeInfo', { number: episode.episode_number, title: episode.title })"
            :name="episode.episode_number"
          >
            <div class="episode-info">
              <p><strong>{{ $t('scriptUpload.sceneCount', { count: episode.scenes.length }) }}</strong></p>
              
              <el-table :data="episode.scenes" size="small" border>
                <el-table-column prop="storyboard_number" :label="$t('scriptUpload.sceneNumber')" width="80" />
                <el-table-column prop="title" :label="$t('scriptUpload.sceneTitle')" width="150" />
                <el-table-column prop="location" :label="$t('scriptUpload.location')" width="120" />
                <el-table-column prop="time" :label="$t('scriptUpload.time')" width="100" />
                <el-table-column prop="characters" :label="$t('scriptUpload.characters')" width="150" />
                <el-table-column :label="$t('scriptUpload.dialogue')">
                  <template #default="{ row }">
                    <div class="dialogue-preview">{{ row.dialogue }}</div>
                  </template>
                </el-table-column>
              </el-table>
            </div>
          </el-collapse-item>
        </el-collapse>
      </div>
    </template>

    <template #footer>
      <el-button @click="handleClose">{{ $t('common.cancel') }}</el-button>
      <el-button v-if="!parseResult" type="primary" @click="handleParse" :loading="parsing">
        {{ $t('scriptUpload.parseAction') }}
      </el-button>
      <el-button v-else type="success" @click="handleSave" :loading="saving">
        {{ $t('scriptUpload.saveToProject') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, reactive } from 'vue'
import { ElMessage } from 'element-plus'
import { generationAPI } from '@/api/generation'
import type { ParseScriptResult } from '@/types/generation'

interface Props {
  modelValue: boolean
  dramaId: string
}

const props = defineProps<Props>()
const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  success: []
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (val) => emit('update:modelValue', val)
})

const form = reactive({
  script_content: '',
  auto_split: true
})

const parsing = ref(false)
const saving = ref(false)
const parseResult = ref<ParseScriptResult>()
const activeEpisode = ref<number>()

const totalScenes = computed(() => {
  if (!parseResult.value) return 0
  return parseResult.value.episodes.reduce((sum, ep) => sum + ep.scenes.length, 0)
})

const handleParse = async () => {
  if (!form.script_content.trim()) {
    ElMessage.warning(t('scriptUpload.inputPrompt'))
    return
  }

  parsing.value = true
  try {
    parseResult.value = await generationAPI.parseScript({
      drama_id: props.dramaId,
      script_content: form.script_content,
      auto_split: form.auto_split
    })
    ElMessage.success(t('scriptUpload.parseSuccessMsg'))
  } catch (error: any) {
    ElMessage.error(error.message || t('common.actionFailed'))
  } finally {
    parsing.value = false
  }
}

const handleSave = async () => {
  if (!parseResult.value) return

  saving.value = true
  try {
    // TODO: 调用Lưu接口将解析结果Lưu到数据库
    ElMessage.success(t('scriptUpload.saveSuccessMsg'))
    emit('success')
    handleClose()
  } catch (error: any) {
    ElMessage.error(error.message || t('scriptUpload.saveFailedMsg'))
  } finally {
    saving.value = false
  }
}

const handleClose = () => {
  visible.value = false
  form.script_content = ''
  form.auto_split = true
  parseResult.value = undefined
  activeEpisode.value = undefined
}
</script>

<style scoped>
.form-tip {
  margin-top: 8px;
  font-size: 12px;
  color: #909399;
}

.parse-result {
  margin-top: 20px;
}

.summary-box {
  margin: 20px 0;
  padding: 15px;
  background: #f5f7fa;
  border-radius: 8px;
}

.summary-box h4 {
  margin: 0 0 10px 0;
  font-size: 14px;
  color: #303133;
}

.summary-box p {
  margin: 0;
  line-height: 1.6;
  color: #606266;
}

.episode-info {
  padding: 10px 0;
}

.dialogue-preview {
  max-height: 60px;
  overflow: hidden;
  text-overflow: ellipsis;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  font-size: 12px;
  line-height: 1.5;
}

:deep(.el-collapse-item__header) {
  font-weight: 500;
  color: #303133;
}
</style>
