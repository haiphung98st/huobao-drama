<template>
  <el-dialog
    :model-value="modelValue"
    @update:model-value="emit('update:modelValue', $event)"
    title="One-Click AI Video Studio"
    width="700px"
    :close-on-click-modal="false"
    class="one-click-dialog"
  >
    <el-form v-if="!running && !result" :model="form" label-position="top">
      <!-- Mode selector -->
      <el-form-item label="Render Engine">
        <el-radio-group v-model="mode" style="width: 100%">
          <el-radio-button value="remotion_vector">
            🐰 Thỏ's Little World (Vector SVG · Free · ~35s)
          </el-radio-button>
          <el-radio-button value="ai_storyboard">
            🎬 AI Storyboard (Image/Video API)
          </el-radio-button>
        </el-radio-group>
      </el-form-item>

      <!-- Common title & format -->
      <el-row :gutter="12">
        <el-col :span="mode === 'remotion_vector' ? 14 : 14">
          <el-form-item label="Episode / Project Title" required>
            <el-input
              v-model="form.title"
              :placeholder="
                mode === 'remotion_vector'
                  ? 'e.g., Thỏ\'s Little World — Tập 2: Chọn bỉm ban đêm'
                  : 'e.g., Nhà Bé Thỏ — Tập 2: Chọn bỉm ban đêm'
              "
            />
          </el-form-item>
        </el-col>
        <el-col :span="10" v-if="mode === 'remotion_vector'">
          <el-form-item label="Channel Name">
            <el-input v-model="form.channel_name" placeholder="Thỏ's Little World" />
          </el-form-item>
        </el-col>
        <el-col :span="10" v-else>
          <el-form-item label="Format">
            <el-radio-group v-model="form.aspect_ratio" style="width: 100%">
              <el-radio-button value="9:16">9:16 TikTok</el-radio-button>
              <el-radio-button value="16:9">16:9 YouTube</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </el-col>
      </el-row>

      <!-- AI Storyboard-only fields -->
      <el-row v-if="mode === 'ai_storyboard'" :gutter="12">
        <el-col :span="12">
          <el-form-item label="Visual Style Preset">
            <el-select v-model="form.style" style="width: 100%">
              <el-option value="nha_be_tho" label="Thỏ's Little World (2D Pastel #4A3228)" />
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

      <!-- Hook lines -->
      <el-row :gutter="12">
        <el-col :span="12">
          <el-form-item label="Hook Line 1 (optional)">
            <el-input v-model="form.hook_top" placeholder="e.g., Bỉm 150K vs 350K" />
          </el-form-item>
        </el-col>
        <el-col :span="12">
          <el-form-item label="Hook Headline (optional)">
            <el-input v-model="form.hook_main" placeholder="e.g., KHÁC NHAU CHỖ NÀO?" />
          </el-form-item>
        </el-col>
      </el-row>

      <!-- Script input -->
      <el-form-item required>
        <template #label>
          <div class="script-label-row">
            <span>Script (paste Vietnamese script — optional prefixes like Mẹ Thỏ: / Bà Nội:)</span>
            <el-button
              v-if="mode === 'remotion_vector'"
              size="small"
              text
              type="primary"
              @click="loadSample"
            >
              Load Sample (Ep 2)
            </el-button>
          </div>
        </template>
        <el-input
          v-model="form.script"
          type="textarea"
          :rows="7"
          :placeholder="
            mode === 'remotion_vector'
              ? 'Each sentence becomes an animated scene with crisp vector SVG Mẹ Thỏ, feminine Bé Thỏ, and Bà Nội, Vietnamese Edge TTS (vi-VN-HoaiMyNeural), warm kalimba BGM (-15 LUFS), and Be Vietnam Pro captions.'
              : 'Paste your script here. AI will extract characters, reuse matching library sheets, generate scenes & frames, synthesize Vietnamese Edge TTS voiceover, render Be Vietnam Pro captions, mix ducked BGM, and export a final MP4.'
          "
        />
      </el-form-item>

      <div v-if="mode === 'remotion_vector'" class="vector-note">
        ✓ 100% crisp vector SVG rigs (blinking, lip-sync, waving, bunny ears) • 0 API cost • 9:16 TikTok (1080×1920, 30fps) • automatic waveform check.
      </div>
      <div v-else class="switch-row">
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
        <template v-if="mode === 'remotion_vector'">
          Auto-splitting beats → Vietnamese Edge TTS (vi-VN-HoaiMyNeural) + Kalimba BGM → Remotion 1080×1920 Vector SVG Render → Waveform Check.
        </template>
        <template v-else>
          Running full pipeline: Characters → Library Reuse → Scenes → Storyboards → Frames → Edge TTS → Be Vietnam Pro Captions → FFmpeg Merge &amp; Waveform Check.
        </template>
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
        <div>
          <strong>Engine:</strong>
          {{ result.mode === "remotion_vector" ? "Thỏ's Little World (Vector SVG)" : "AI Storyboard" }}
        </div>
        <div>
          <strong>Resolution:</strong> {{ result.resolution }} |
          <strong>Duration:</strong> {{ (result.total_duration_sec || 0).toFixed(1) }}s |
          <strong>Scenes:</strong> {{ result.shot_count }}
        </div>
        <div v-if="result.waveform_report">
          <strong>Audio Waveform:</strong>
          {{ result.waveform_report.audio_coverage_pct?.toFixed(1) }}% coverage,
          mean {{ result.waveform_report.mean_volume_db?.toFixed(1) }} dB,
          trailing drop: {{ result.waveform_report.has_trailing_drop ? "Yes" : "No" }}
        </div>
        <div class="result-links">
          <a v-if="result.video_url" :href="result.video_url" target="_blank" download>Download MP4</a>
          <a v-if="result.subtitle_url" :href="result.subtitle_url" target="_blank" download>Download SRT</a>
          <el-button v-if="result.drama_id" size="small" type="primary" @click="openEpisode">
            Open in Editor
          </el-button>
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
          {{ mode === "remotion_vector" ? "Render Vector Video" : "Generate Full Video" }}
        </el-button>
      </template>
      <template v-else-if="running">
        <el-button disabled>Rendering...</el-button>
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

defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  (e: "update:modelValue", value: boolean): void;
  (e: "completed"): void;
}>();

const router = useRouter();
const mode = ref<"remotion_vector" | "ai_storyboard">("remotion_vector");

const form = ref({
  title: "",
  channel_name: "Thỏ's Little World",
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

const loadSample = () => {
  form.value.title = "Thỏ's Little World — Tập 2: Chọn bỉm ban đêm";
  form.value.channel_name = "Thỏ's Little World";
  form.value.hook_top = "Bỉm ban đêm cho bé";
  form.value.hook_main = "CHỌN MỎNG HAY DÀY?";
  form.value.script = [
    "Mẹ Thỏ: Bỉm ban đêm nên chọn loại mỏng thoáng hay dày thấm hút hơn?",
    "Bà Nội: Hồi xưa bà dùng tã vải, bé vẫn lớn phà phà đấy thôi!",
    "Mẹ Thỏ: Quan trọng nhất là lõi thấm nhanh và vách chống tràn mềm mại, để bé ngủ thẳng giấc không bị hăm.",
    "Mẹ Thỏ: Sáng dậy mông bé vẫn khô ráo, ngủ ngon hơn hẳn!",
    "Mẹ Thỏ: Nhà mẹ đang dùng bỉm nào cho bé? Bình luận bên dưới nhé!",
  ].join("\n");
};

const stopPolling = () => {
  if (pollTimer !== null) {
    window.clearInterval(pollTimer);
    pollTimer = null;
  }
};

const startPipeline = async () => {
  running.value = true;
  progress.value = 5;
  stageMessage.value =
    mode.value === "remotion_vector"
      ? "Preparing Thỏ's Little World vector render..."
      : "Creating project & starting pipeline...";
  result.value = null;

  try {
    const endpoint = mode.value === "remotion_vector" ? "/pipeline/remotion" : "/pipeline/one-click";
    const body =
      mode.value === "remotion_vector"
        ? {
            title: form.value.title,
            channel_name: form.value.channel_name || "Thỏ's Little World",
            hook_top: form.value.hook_top,
            hook_main: form.value.hook_main,
            script: form.value.script,
          }
        : {
            title: form.value.title,
            script: form.value.script,
            style: form.value.style,
            aspect_ratio: form.value.aspect_ratio,
            hook_top: form.value.hook_top,
            hook_main: form.value.hook_main,
            image_model: form.value.image_model || undefined,
            reuse_library: form.value.reuse_library,
            generate_videos: form.value.generate_videos,
          };

    const startRes: any = await request.post(endpoint, body);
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
          ElMessage.success("Video rendered successfully!");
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
.script-label-row {
  width: 100%;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}
.vector-note {
  font-size: 12px;
  padding: 8px 12px;
  border-radius: 8px;
  background: rgba(46, 158, 107, 0.12);
  color: var(--el-text-color-primary);
}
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
