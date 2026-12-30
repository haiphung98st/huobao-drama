<template>
  <el-dialog
    :model-value="modelValue"
    @update:model-value="emit('update:modelValue', $event)"
    title="One-Click AI Video Studio"
    width="760px"
    top="4vh"
    :close-on-click-modal="false"
    class="one-click-dialog"
  >
    <el-form v-if="!running && !result" :model="form" label-position="top">
      <!-- Mode selector -->
      <el-form-item label="Render Engine">
        <el-radio-group v-model="mode" style="width: 100%" @change="onModeChange">
          <el-radio-button value="remotion_vector">
            🐰 2D/2.5D Vector
          </el-radio-button>
          <el-radio-button value="cartoon_cast">
            🎭 Cartoon Cast (167)
          </el-radio-button>
          <el-radio-button value="blender_25d">
            🧊 Blender 2.5D
          </el-radio-button>
          <el-radio-button value="ai_storyboard">
            🎬 AI Storyboard
          </el-radio-button>
        </el-radio-group>
      </el-form-item>

      <!-- Cartoon Cast Studio (CCS-FREE-1) status & selectors -->
      <template v-if="mode === 'cartoon_cast'">
        <el-row :gutter="10">
          <el-col :span="7">
            <el-form-item label="Character Left">
              <el-select v-model="form.char_left" filterable style="width: 100%">
                <el-option v-for="ch in CCS_CHARS" :key="ch.id" :value="ch.id" :label="ch.label" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="7">
            <el-form-item label="Character Right">
              <el-select v-model="form.char_right" filterable style="width: 100%">
                <el-option v-for="ch in CCS_CHARS" :key="ch.id" :value="ch.id" :label="ch.label" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="5">
            <el-form-item label="Lighting">
              <el-select v-model="form.ccs_theme" style="width: 100%">
                <el-option value="sunset" label="Sunset" />
                <el-option value="morning" label="Morning" />
                <el-option value="night" label="Night" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="5">
            <el-form-item label="Format">
              <el-select v-model="form.aspect_ratio" style="width: 100%">
                <el-option value="9:16" label="9:16 TikTok" />
                <el-option value="16:9" label="16:9 Wide" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
      </template>

      <!-- Blender 2.5D live status & config -->
      <template v-if="mode === 'blender_25d'">
        <el-alert
          v-if="blenderStatus && !blenderStatus.ready"
          type="warning"
          :closable="false"
          show-icon
          style="margin-bottom: 12px"
        >
          <template #title>Blender 5.x is not installed on this Mac yet</template>
          <div style="font-size: 12px; line-height: 1.5">
            Free ~5 GB disk space first, then run <code>brew install --cask blender</code>.
            For instant 2.5D depth right now (0 extra disk space), pick <strong>🐰 2D / 2.5D Parallax</strong>.
          </div>
        </el-alert>
        <el-alert
          v-else-if="blenderStatus && blenderStatus.ready"
          type="success"
          :closable="false"
          show-icon
          style="margin-bottom: 12px"
        >
          <template #title>Blender 2.5D ready ({{ blenderStatus.blender_path }})</template>
        </el-alert>
      </template>

      <!-- Common title & channel -->
      <el-row :gutter="12">
        <el-col :span="mode === 'cartoon_cast' || mode === 'blender_25d' ? 24 : 14">
          <el-form-item label="Episode / Project Title" required>
            <el-input
              v-model="form.title"
              :placeholder="
                mode === 'cartoon_cast'
                  ? 'e.g., Cartoon Cast — Chuyện buổi chiều với Bà'
                  : 'e.g., Thỏ\'s Little World — Tập 2: Chọn bỉm ban đêm'
              "
            />
          </el-form-item>
        </el-col>
        <el-col :span="10" v-if="mode === 'remotion_vector'">
          <el-form-item label="Channel Name">
            <el-input v-model="form.channel_name" placeholder="Thỏ's Little World" />
          </el-form-item>
        </el-col>
        <el-col :span="10" v-else-if="mode === 'ai_storyboard'">
          <el-form-item label="Format">
            <el-radio-group v-model="form.aspect_ratio" style="width: 100%">
              <el-radio-button value="9:16">9:16 TikTok</el-radio-button>
              <el-radio-button value="16:9">16:9 YouTube</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </el-col>
      </el-row>

      <!-- Channel Preset / Topic Prop / CTA Mode (Vector SVG) -->
      <el-row v-if="mode === 'remotion_vector'" :gutter="10">
        <el-col :span="9">
          <el-form-item label="Channel Preset">
            <el-select v-model="form.channel_preset" style="width: 100%" @change="onPresetChange">
              <el-option value="tho_little_world" label="🐰 Thỏ's Little World" />
              <el-option value="finance_tips" label="💰 Tiền Thông Minh" />
              <el-option value="tech_daily" label="📱 Mẹo Công Nghệ 60s" />
              <el-option value="daily_knowledge" label="📚 Kiến Thức Mỗi Ngày" />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="Topic Prop">
            <el-select v-model="form.topic_prop" style="width: 100%">
              <el-option value="auto" label="Auto-detect" />
              <el-option value="bottles" label="Baby Bottles" />
              <el-option value="diaper" label="Diaper" />
              <el-option value="cream" label="Diaper Cream" />
              <el-option value="thermometer" label="Thermometer" />
              <el-option value="money" label="Money / Coin" />
              <el-option value="phone" label="Smartphone" />
              <el-option value="book" label="Book" />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="7">
          <el-form-item label="Outro CTA">
            <el-select v-model="form.cta_mode" style="width: 100%">
              <el-option value="cta_follow" label="Follow (No-Sales)" />
              <el-option value="cta_cart" label="Cart (Affiliate)" />
            </el-select>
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

      <!-- Visual style + 2.5D camera options (Remotion) -->
      <el-row v-if="mode === 'remotion_vector'" :gutter="10" align="middle" style="margin-bottom: 8px">
        <el-col :span="10">
          <el-form-item label="Art Style" style="margin-bottom: 0">
            <el-radio-group v-model="form.visual_style" size="small" style="width: 100%">
              <el-radio-button value="pastel">Cute Pastel</el-radio-button>
              <el-radio-button value="comic_doodle">Comic Doodle</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </el-col>
        <el-col :span="7" style="padding-top: 18px">
          <el-checkbox v-model="form.camera_25d">2.5D Room &amp; Cam</el-checkbox>
        </el-col>
        <el-col :span="7" style="padding-top: 18px">
          <el-checkbox v-model="form.word_pop_caption">Word-Pop Cap</el-checkbox>
        </el-col>
      </el-row>

      <!-- Hook lines (only for Remotion & AI Storyboard) -->
      <el-row v-if="mode === 'remotion_vector' || mode === 'ai_storyboard'" :gutter="12">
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
      <el-form-item required class="script-form-item">
        <template #label>
          <span class="script-label-text">
            {{
              mode === "cartoon_cast"
                ? "Script (Vietnamese · optional: A: / B:)"
                : "Script (Vietnamese · optional: Mẹ Thỏ: / Bà Nội:)"
            }}
          </span>
          <el-button
            v-if="mode === 'remotion_vector' || mode === 'cartoon_cast'"
            size="small"
            text
            type="primary"
            class="sample-btn"
            @click="loadSample"
          >
            Load Sample
          </el-button>
        </template>
        <el-input
          v-model="form.script"
          type="textarea"
          :rows="4"
          :placeholder="
            mode === 'remotion_vector'
              ? 'Each sentence becomes an animated scene with crisp vector SVG Mẹ Thỏ, feminine Bé Thỏ, and Bà Nội, Vietnamese Edge TTS (vi-VN-HoaiMyNeural), warm kalimba BGM (-15 LUFS), and Be Vietnam Pro captions.'
              : 'Paste your script here. AI will extract characters, reuse matching library sheets, generate scenes & frames, synthesize Vietnamese Edge TTS voiceover, render Be Vietnam Pro captions, mix ducked BGM, and export a final MP4.'
          "
        />
      </el-form-item>

      <div v-if="mode === 'remotion_vector'" class="vector-note">
        ✓ Vector SVG • {{ form.visual_style === 'comic_doodle' ? 'Comic Doodle 8fps' : 'Cute Pastel v4' }} • 0 đ • 1080×1920 30fps
      </div>
      <div v-else-if="mode === 'cartoon_cast'" class="vector-note">
        ✓ Cartoon Cast Studio (CCS-FREE-1) • {{ ccsStatus?.cast_count || 167 }} chars • {{ ccsStatus?.sfx_types || 131 }} CC0 SFX • Painted 2D + Joint Gate • Free
      </div>
      <div v-else-if="mode === 'blender_25d'" class="vector-note">
        ✓ Real 3D rooms (attic / soundstage / street), Freestyles, moving cameras — requires Blender 5.x installed locally.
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
        <template v-else-if="mode === 'cartoon_cast'">
          Edge TTS voiceover → Cartoon Cast scene (167 chars) → real CC0 SFX cues &amp; mix → Chrome canvas render + Joint Gate → Waveform Check.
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
          {{
            result.mode === "remotion_vector"
              ? "Thỏ's Little World (Vector SVG)"
              : result.mode === "cartoon_cast"
                ? "Cartoon Cast Studio (CCS-FREE-1)"
                : result.mode === "blender_25d"
                  ? "Blender 2.5D"
                  : "AI Storyboard"
          }}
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
        <el-button
          type="primary"
          :disabled="!canStart || (mode === 'blender_25d' && !(blenderStatus && blenderStatus.ready))"
          @click="startPipeline"
        >
          {{
            mode === "remotion_vector"
              ? "Render Vector Video"
              : mode === "cartoon_cast"
                ? "Render Cartoon Cast"
                : mode === "blender_25d"
                  ? "Render Blender 2.5D"
                  : "Generate Full Video"
          }}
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
const mode = ref<"remotion_vector" | "cartoon_cast" | "blender_25d" | "ai_storyboard">("remotion_vector");
const blenderStatus = ref<any>(null);
const ccsStatus = ref<any>(null);

const CCS_CHARS = [
  { id: "clerk", label: "Clerk (Modern)" },
  { id: "manager", label: "Manager" },
  { id: "student", label: "Student" },
  { id: "grandma_modern", label: "Grandma (Modern)" },
  { id: "grandmother", label: "Grandmother" },
  { id: "elder", label: "Elder" },
  { id: "doctor_old", label: "Doctor (Old)" },
  { id: "reporter", label: "Reporter" },
  { id: "king", label: "King" },
  { id: "queen_mother", label: "Queen Mother" },
  { id: "princess", label: "Princess" },
  { id: "dragon_emperor", label: "Dragon Emperor" },
  { id: "samurai", label: "Samurai" },
  { id: "knight", label: "Knight" },
  { id: "pilot", label: "Pilot" },
  { id: "baby_1", label: "Baby 1" },
  { id: "girl_dark", label: "Girl (Dark hair)" },
  { id: "boy_cap", label: "Boy (Cap)" },
];

const onModeChange = async (val: string) => {
  if (val === "blender_25d" && !blenderStatus.value) {
    try {
      blenderStatus.value = await request.get("/pipeline/blender25d/status");
    } catch {
      blenderStatus.value = { ready: false };
    }
  } else if (val === "cartoon_cast" && !ccsStatus.value) {
    try {
      ccsStatus.value = await request.get("/pipeline/cartoon-cast/status");
    } catch {
      ccsStatus.value = { ready: false };
    }
  }
};

const PRESET_META: Record<
  string,
  { channelName: string; cta: "cta_cart" | "cta_follow"; prop: string; sampleTitle: string; hookTop: string; hookMain: string; script: string }
> = {
  tho_little_world: {
    channelName: "Thỏ's Little World",
    cta: "cta_cart",
    prop: "auto",
    sampleTitle: "Thỏ's Little World — Tập 2: Chọn bỉm ban đêm",
    hookTop: "Bỉm ban đêm cho bé",
    hookMain: "CHỌN MỎNG HAY DÀY?",
    script: [
      "Mẹ Thỏ: Bỉm ban đêm nên chọn loại mỏng thoáng hay dày thấm hút hơn?",
      "Bà Nội: Hồi xưa bà dùng tã vải, bé vẫn lớn phà phà đấy thôi!",
      "Mẹ Thỏ: Quan trọng nhất là lõi thấm nhanh và vách chống tràn mềm mại, để bé ngủ thẳng giấc không bị hăm.",
      "Mẹ Thỏ: Sáng dậy mông bé vẫn khô ráo, ngủ ngon hơn hẳn!",
      "Mẹ Thỏ: Nhà mẹ đang dùng bỉm nào cho bé? Bình luận bên dưới nhé!",
    ].join("\n"),
  },
  finance_tips: {
    channelName: "Tiền Thông Minh",
    cta: "cta_follow",
    prop: "money",
    sampleTitle: "Tiền Thông Minh — Quỹ dự phòng 6 tháng",
    hookTop: "Lương 10 triệu / tháng",
    hookMain: "CÁCH GIỮ TIỀN ĐẦU TIÊN",
    script: [
      "Khoan hãy đầu tư nếu bạn chưa có quỹ dự phòng 6 tháng!",
      "Bà Nội: Hồi xưa có đồng nào bà cất đồng đấy cho chắc ăn.",
      "Mẹo quan trọng là tách riêng 20% thu nhập ngay khi lương về tài khoản.",
      "Lưu lại và follow kênh để xem thêm mẹo tài chính dễ áp dụng nhé!",
    ].join("\n"),
  },
  tech_daily: {
    channelName: "Mẹo Công Nghệ 60s",
    cta: "cta_follow",
    prop: "phone",
    sampleTitle: "Mẹo Công Nghệ 60s — Dọn bộ nhớ điện thoại",
    hookTop: "Điện thoại báo đầy bộ nhớ",
    hookMain: "3 MẸO GIẢI PHÓNG NGAY",
    script: [
      "Điện thoại cứ báo đầy dung lượng dù chẳng chụp thêm ảnh?",
      "Quan trọng là dọn bộ nhớ đệm của các app nhắn tin và xóa video tải trùng.",
      "Làm xong máy nhẹ hẳn, mở app nhanh hơn thấy rõ!",
      "Follow kênh để cập nhật thêm mẹo công nghệ mỗi ngày nhé!",
    ].join("\n"),
  },
  daily_knowledge: {
    channelName: "Kiến Thức Mỗi Ngày",
    cta: "cta_follow",
    prop: "book",
    sampleTitle: "Kiến Thức Mỗi Ngày — Quy tắc 2 phút",
    hookTop: "Hay trì hoãn việc nhỏ?",
    hookMain: "THỬ QUY TẮC 2 PHÚT!",
    script: [
      "Việc nào làm chưa tới 2 phút thì đừng ghi vào danh sách, hãy làm ngay!",
      "Bà Nội: Làm gọn tay từ nhỏ thì đầu óc lúc nào cũng nhẹ.",
      "Thói quen nhỏ này giúp bạn bớt áp lực và tập trung hơn mỗi ngày!",
      "Lưu lại và follow để học thêm mẹo sống hay nhé!",
    ].join("\n"),
  },
};

const form = ref({
  title: "",
  channel_name: "Thỏ's Little World",
  channel_preset: "tho_little_world",
  topic_prop: "auto",
  cta_mode: "cta_follow" as "cta_cart" | "cta_follow",
  visual_style: "pastel" as "pastel" | "comic_doodle",
  camera_25d: true,
  word_pop_caption: false,
  char_left: "clerk",
  char_right: "grandma_modern",
  ccs_theme: "sunset",
  style: "nha_be_tho",
  aspect_ratio: "9:16",
  hook_top: "",
  hook_main: "",
  image_model: "",
  script: "",
  reuse_library: true,
  generate_videos: false,
});

const onPresetChange = (presetId: string) => {
  const m = PRESET_META[presetId];
  if (!m) return;
  form.value.channel_name = m.channelName;
  form.value.cta_mode = m.cta;
  form.value.topic_prop = m.prop;
};

const running = ref(false);
const progress = ref(0);
const stageMessage = ref("Starting pipeline...");
const result = ref<any>(null);
let pollTimer: number | null = null;

const canStart = computed(
  () => form.value.title.trim().length > 0 && form.value.script.trim().length >= 10,
);

const loadSample = () => {
  if (mode.value === "cartoon_cast") {
    form.value.title = "Cartoon Cast — Chuyện buổi chiều với Bà";
    form.value.char_left = "clerk";
    form.value.char_right = "grandma_modern";
    form.value.ccs_theme = "sunset";
    form.value.script = [
      "A: Bà ơi, cháu mới đi làm về mệt quá!",
      "B: Hồi xưa bà đi bộ mười cây số vẫn khỏe re đấy thôi!",
      "A: Nghe bà nói xong cháu tỉnh cả người luôn!",
    ].join("\n");
    return;
  }
  const m = PRESET_META[form.value.channel_preset] || PRESET_META.tho_little_world;
  form.value.title = m.sampleTitle;
  form.value.channel_name = m.channelName;
  form.value.hook_top = m.hookTop;
  form.value.hook_main = m.hookMain;
  form.value.script = m.script;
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
    const endpoint =
      mode.value === "remotion_vector"
        ? "/pipeline/remotion"
        : mode.value === "cartoon_cast"
          ? "/pipeline/cartoon-cast"
          : mode.value === "blender_25d"
            ? "/pipeline/blender25d"
            : "/pipeline/one-click";
    const body =
      mode.value === "remotion_vector"
        ? {
            title: form.value.title,
            channel_name: form.value.channel_name || "Thỏ's Little World",
            channel_preset: form.value.channel_preset,
            topic_prop: form.value.topic_prop,
            cta_mode: form.value.cta_mode,
            visual_style: form.value.visual_style,
            camera_25d: form.value.camera_25d,
            word_pop_caption: form.value.word_pop_caption,
            hook_top: form.value.hook_top,
            hook_main: form.value.hook_main,
            script: form.value.script,
          }
        : mode.value === "cartoon_cast"
          ? {
              title: form.value.title,
              script: form.value.script,
              char_left: form.value.char_left,
              char_right: form.value.char_right,
              orientation: form.value.aspect_ratio,
              theme: form.value.ccs_theme,
            }
          : mode.value === "blender_25d"
          ? {
              title: form.value.title,
              script: form.value.script,
              render_stills: true,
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
.one-click-dialog :deep(.el-form-item) {
  margin-bottom: 12px;
}
.one-click-dialog :deep(.el-dialog__body) {
  padding-top: 10px;
  padding-bottom: 10px;
}
.script-form-item :deep(.el-form-item__label) {
  display: inline-flex;
  align-items: center;
  width: 100%;
  padding-right: 0;
  white-space: nowrap;
}
.script-label-text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
}
.sample-btn {
  margin-left: auto;
  padding: 2px 8px;
  font-weight: 600;
  color: #60a5fa !important;
}
.one-click-dialog :deep(.el-button--primary.is-disabled) {
  color: rgba(255, 255, 255, 0.85) !important;
  background-color: #475569 !important;
  border-color: #475569 !important;
}
.vector-note {
  font-size: 12px;
  padding: 7px 12px;
  border-radius: 8px;
  background: rgba(46, 158, 107, 0.14);
  color: var(--el-text-color-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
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
