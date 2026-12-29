<template>
  <el-dialog
    :model-value="modelValue"
    @update:model-value="emit('update:modelValue', $event)"
    title="One-Click AI Video Studio"
    width="680px"
    :close-on-click-modal="false"
    class="one-click-dialog"
  >
    <el-form v-if="!running && !result" :model="form" label-position="top">
      <el-row :gutter="12">
        <el-col :span="14">
          <el-form-item label="Project Title" required>
            <el-input
              v-model="form.title"
              placeholder="e.g., Nhà Bé Thỏ — Tập 2: Chọn bỉm ban đêm"
            />
          </el-form-item>
        </el-col>
        <el-col :span="10">
          <el-form-item label="Format">
            <el-radio-group v-model="form.aspect_ratio" style="width: 100%">
              <el-radio-button value="9:16">9:16 TikTok</el-radio-button>
              <el-radio-button value="16:9">16:9 YouTube</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </el-col>
      </el-row>

      <el-row :gutter="12">
        <el-col :span="12">
          <el-form-item label="Visual Style Preset">
            <el-select v-model="form.style" style="width: 100%">
              <el-option value="nha_be_tho" label="Nhà Bé Thỏ (2D Pastel #4A3228)" />
              <el-option value="cinematic_realistic" label="Cinematic Realistic (35mm)" />
              <el-option value="ghibli" label="Ghibli Watercolor" />
              <el-option value="guoman3d" label="3D Folklore / Cinematic" />
              <el-option value="urban" label="Modern Webtoon" />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="12">
          <el-form-item label="Image Model (optional)">
            <el-input
              v-model="form.image_model"
              placeholder="Default active config (e.g. black-forest-labs/flux-3-image-klein)"
            />
          </el-form-item>
        </el-col>
      </el-row>

      <el-row :gutter="12">
        <el-col :span="12">
          <el-form-item label="Hook Line 1 (optional)">
            <el-input v-model="form.hook_top" placeholder="e.g., Bình sữa 50K vs 300K" />
          </el-form-item>
        </el-col>
        <el-col :span="12">
          <el-form-item label="Hook Headline (optional)">
            <el-input v-model="form.hook_main" placeholder="e.g., TRẢ THÊM CHO CÁI GÌ?" />
          </el-form-item>
        </el-col>
      </el-row>

      <el-form-item label="Script (paste full script — Vietnamese or English)" required>
        <el-input
          v-model="form.script"
          type="textarea"
          :rows="7"
          placeholder="Paste your script here. AI will extract characters, reuse matching library sheets, generate scenes & frames, synthesize Vietnamese Edge TTS voiceover, render Be Vietnam Pro captions, mix ducked BGM, and export a final MP4."
        />
      </el-form-item>

      <div class="switch-row">
        <el-checkbox v-model="form.reuse_library">
          Auto-reuse Character Library (0 AI cost for matching names like Bé Thỏ, Mẹ Thỏ, Bà Nội)
        </el-checkbox>
        <el-checkbox v-model="form.generate_videos">
          Also generate AI I2V video clips (requires paid video balance; off = fast Ken Burns motion)
        </el-checkbox>
      </div>
    </el-form>

    <!-- Progress view -->
    <div v-else-if="running" class="progress-panel">
      <el-progress :percentage="progress" :stroke-width="14" striped striped-flow />
      <p class="stage-message">{{ stageMessage }}</p>
      <p class="stage-hint">
        Running full pipeline: Characters → Library Reuse → Scenes → Storyboards → Frames → Edge TTS → Be Vietnam Pro Captions → FFmpeg Merge & Waveform Check.
      </p>
    </div>

    <!-- Completed result view -->
    <div v-else-if="result" class="result-panel">
      <div class="result-video-wrap">
        <video
          v-if="result.video_url"
          :src="result.video_url"
          controls
          playsinline
          class="result-video"
        />
      </div>
      <div class="result-meta">
        <div><strong>Resolution:</strong> {{ result.resolution }} | <strong>Duration:</strong> {{ (result.total_duration_sec || 0).toFixed(1) }}s | <strong>Shots:</strong> {{ result.shot_count }}</div>
        <div v-if="result.waveform_report">
          <strong>Audio Waveform:</strong>
          {{ result.waveform_report.audio_coverage_pct?.toFixed(1) }}% coverage,
          mean {{ result.waveform_report.mean_volume_db?.toFixed(1) }} dB,
          trailing drop: {{ result.waveform_report.has_trailing_drop ? "Yes" : "No" }}
        </div>
        <div class="result-links">
          <a v-if="result.video_url" :href="result.video_url" target="_blank" download>Download MP4</a>
          <a v-if="result.subtitle_url" :href="result.subtitle_url" target="_blank" download>Download SRT</a>
          <el-button size="small" type="primary" @click="openEpisode">Open in Editor</el-button>
        </div>
        <el-alert
          v-if="result.warnings && result.warnings.length > 0"
          type="warning"
          :closable="false"
          style="margin-top: 10px"
        >
          <template #title>{{ result.warnings.length }} note(s) during auto-run</template>
          <ul style="margin: 4px 0 0 16px; padding: 0; font-size: 12px">
            <li v-for="(w, i) in result.warnings.slice(0, 6)" :key="i">{{ w }}</li>
          </ul>
        </el-alert>
      </div>
    </div>

    <template #footer>
      <template v-if="!running && !result">
        <el-button @click="emit('update:modelValue', false)">Cancel</el-button>
        <el-button type="primary" :disabled="!canStart" @click="startPipeline">
          Generate Full Video
        </el-button>
      </template>
      <template v-else-if="running">
        <el-button disabled>Running...</el-button>
      </template>
      <template v-else>
        <el-button @click="resetForm">New Video</el-button>
        <el-button type="primary" @click="emit('update:modelValue', false)">Done</el-button>
      </template>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, onUnmounted } from "vue";
import { useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import request from "@/utils/request";

const props = defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  (e: "update:modelValue", value: boolean): void;
  (e: "completed"): void;
}>();

const router = useRouter();
const form = ref({
  title: "",
  style: "nha_be_tho",
  aspect_ratio: "9:16",
  hook_top: "",
  hook_main: "",
  image_model: "",
  script: "",
  reuse_library: true,
  generate_videos: false,
});

const running = ref(false);
const progress = ref(0);
const stageMessage = ref("Starting pipeline...");
const result = ref<any>(null);
let pollTimer: number | null = null;

const canStart = computed(
  () => form.value.title.trim().length > 0 && form.value.script.trim().length >= 10,
);

const stopPolling = () => {
  if (pollTimer !== null) {
    window.clearInterval(pollTimer);
    pollTimer = null;
  }
};

const startPipeline = async () => {
  running.value = true;
  progress.value = 5;
  stageMessage.value = "Creating project & starting pipeline...";
  result.value = null;

  try {
    const startRes: any = await request.post("/pipeline/one-click", {
      title: form.value.title,
      script: form.value.script,
      style: form.value.style,
      aspect_ratio: form.value.aspect_ratio,
      hook_top: form.value.hook_top,
      hook_main: form.value.hook_main,
      image_model: form.value.image_model || undefined,
      reuse_library: form.value.reuse_library,
      generate_videos: form.value.generate_videos,
    });

    const taskId = startRes.task_id;
    pollTimer = window.setInterval(async () => {
      try {
        const task: any = await request.get(`/tasks/${taskId}`);
        progress.value = task.progress || progress.value;
        if (task.message) stageMessage.value = task.message;

        if (task.status === "completed") {
          stopPolling();
          running.value = false;
          const parsed =
            typeof task.result === "string" ? JSON.parse(task.result) : task.result;
          result.value = parsed;
          emit("completed");
          ElMessage.success("One-click video completed!");
        } else if (task.status === "failed") {
          stopPolling();
          running.value = false;
          ElMessage.error("Pipeline failed: " + (task.error || "Unknown error"));
        }
      } catch (e: any) {
        stopPolling();
        running.value = false;
        ElMessage.error("Failed to check task status: " + (e.message || ""));
      }
    }, 2000);
  } catch (e: any) {
    running.value = false;
    ElMessage.error("Failed to start pipeline: " + (e.message || "Unknown error"));
  }
};

const openEpisode = () => {
  if (result.value?.drama_id) {
    emit("update:modelValue", false);
    router.push(`/dramas/${result.value.drama_id}/episode/1`);
  }
};

const resetForm = () => {
  result.value = null;
  progress.value = 0;
  stageMessage.value = "";
};

onUnmounted(stopPolling);
</script>

<style scoped lang="scss">
.switch-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 4px;
}
.progress-panel {
  padding: 24px 8px;
  text-align: center;
  .stage-message {
    margin-top: 16px;
    font-weight: 600;
    font-size: 15px;
  }
  .stage-hint {
    margin-top: 8px;
    font-size: 12px;
    opacity: 0.72;
  }
}
.result-panel {
  display: flex;
  gap: 16px;
  align-items: flex-start;
  .result-video-wrap {
    flex: 0 0 220px;
  }
  .result-video {
    width: 100%;
    max-height: 390px;
    border-radius: 10px;
    background: #000;
  }
  .result-meta {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 8px;
    font-size: 13px;
  }
  .result-links {
    display: flex;
    gap: 12px;
    align-items: center;
    margin-top: 6px;
    a {
      color: var(--el-color-primary);
      text-decoration: underline;
    }
  }
}
</style>
