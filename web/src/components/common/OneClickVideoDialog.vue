<template>
  <el-dialog
    :model-value="modelValue"
    @update:model-value="emit('update:modelValue', $event)"
    title="One-Click AI Video Studio"
    width="920px"
    top="2vh"
    :close-on-click-modal="false"
    class="one-click-dialog"
  >
    <!-- Top mode selector + Create/History toggle -->
    <div v-if="!running && !result" class="studio-topbar">
      <el-radio-group v-model="mode" class="engine-tabs" @change="onModeChange">
        <el-radio-button value="remotion_vector">
          🐰 Vector
        </el-radio-button>
        <el-radio-button value="cartoon_cast">
          🎭 Cast (167)
        </el-radio-button>
        <el-radio-button value="blender_25d">
          🧊 Blender 2.5D
        </el-radio-button>
        <el-radio-button value="cpp_3d">
          ✨ C++ 3D (630)
        </el-radio-button>
        <el-radio-button value="ai_storyboard">
          🎬 AI Storyboard
        </el-radio-button>
      </el-radio-group>

      <div class="subview-switch">
        <el-button
          size="small"
          :type="viewTab === 'create' ? 'primary' : 'default'"
          @click="viewTab = 'create'"
        >
          Create
        </el-button>
        <el-button
          size="small"
          :type="viewTab === 'history' ? 'primary' : 'default'"
          @click="openHistoryView"
        >
          History ({{ currentModeHistoryCount }})
        </el-button>
      </div>
    </div>

    <!-- Real graphic example preview banner (Create view) -->
    <div v-if="!running && !result && viewTab === 'create'" class="engine-preview-card">
      <div
        class="preview-thumb-wrap"
        :class="{ 'is-landscape': mode === 'blender_25d' || mode === 'cpp_3d' }"
        title="Click to zoom example"
        @click="zoomPreview = true"
      >
        <img :src="activePreview.img" :alt="activePreview.title" class="preview-thumb" />
        <span class="preview-zoom-pill">Zoom</span>
      </div>
      <div class="preview-info">
        <div class="preview-title-row">
          <span class="preview-title">{{ activePreview.title }}</span>
          <el-tag size="small" type="success" effect="dark">{{ activePreview.cost }}</el-tag>
          <el-tag size="small" effect="plain">{{ activePreview.spec }}</el-tag>
        </div>
        <p class="preview-desc">{{ activePreview.desc }}</p>
        <div class="preview-meta-row">
          <span v-for="chip in activePreview.chips" :key="chip" class="preview-chip">{{ chip }}</span>
        </div>
      </div>
    </div>

    <el-form v-if="!running && !result && viewTab === 'create'" :model="form" label-position="top">

      <!-- Cartoon Cast Studio (CCS-FREE-1) dynamic 1..6 cast & scene controls -->
      <template v-if="mode === 'cartoon_cast'">
        <div class="ccs-controls-row">
          <div class="ccs-cast-header">
            <span class="ccs-cast-title">
              Cast ({{ form.characters.length }} selected · {{ ccsCastTotal }} available)
            </span>
            <el-button
              size="small"
              type="primary"
              plain
              :disabled="form.characters.length >= 6"
              @click="addCastMember"
            >
              + Add Character
            </el-button>
            <el-button size="small" text class="ccs-sheet-btn" @click="showContactSheet = true">
              View {{ ccsCastTotal }} Sheet
            </el-button>
          </div>
          <div class="ccs-env-selects">
            <el-select v-model="form.ccs_theme" size="small" style="width: 112px">
              <el-option value="sunset" label="Sunset" />
              <el-option value="morning" label="Morning" />
              <el-option value="night" label="Night" />
            </el-select>
            <el-select v-model="form.aspect_ratio" size="small" style="width: 120px">
              <el-option value="9:16" label="9:16 TikTok" />
              <el-option value="16:9" label="16:9 Wide" />
            </el-select>
          </div>
        </div>

        <div class="ccs-cast-grid">
          <div v-for="(cid, idx) in form.characters" :key="`${idx}-${cid}`" class="ccs-slot-pill">
            <span class="ccs-slot-badge" :style="{ background: SLOT_COLORS[idx % SLOT_COLORS.length] }">
              {{ SLOT_LETTERS[idx] }}
            </span>
            <img
              :src="`/api/v1/pipeline/cartoon-cast/preview/${cid}`"
              :alt="cid"
              class="ccs-slot-avatar"
              loading="lazy"
            />
            <el-select
              v-model="form.characters[idx]"
              filterable
              size="small"
              class="ccs-slot-select"
              placeholder="Search 167 characters..."
            >
              <el-option-group
                v-for="grp in ccsCastGroups"
                :key="grp.category"
                :label="`${grp.category} (${grp.items.length})`"
              >
                <el-option
                  v-for="ch in grp.items"
                  :key="ch.id"
                  :value="ch.id"
                  :label="ch.label"
                >
                  <div class="ccs-opt-row">
                    <img :src="ch.preview" :alt="ch.id" class="ccs-opt-avatar" loading="lazy" />
                    <span>{{ ch.label }}</span>
                    <span class="ccs-opt-id">{{ ch.id }}</span>
                  </div>
                </el-option>
              </el-option-group>
            </el-select>
            <el-button
              v-if="form.characters.length > 1"
              size="small"
              text
              class="ccs-slot-rm"
              title="Remove character"
              @click="removeCastMember(idx)"
            >
              ×
            </el-button>
          </div>
        </div>
      </template>

      <!-- C++ 3D Styles (MIT, 630 procedural CPU 3D styles) -->
      <template v-if="mode === 'cpp_3d'">
        <div class="cpp-filter-row">
          <el-input
            v-model="cppQuery"
            size="small"
            clearable
            placeholder="Search 630 styles (e.g., rain, 503, glass, noir, ocean)..."
            style="flex: 1"
            @input="debouncedLoadCppStyles"
          />
          <el-select v-model="cppFamily" size="small" style="width: 155px" @change="loadCppStyles">
            <el-option value="all" label="All 15 Families" />
            <el-option
              v-for="f in cppFamilies"
              :key="f.family"
              :value="f.family"
              :label="`${f.family} (${f.count})`"
            />
          </el-select>
          <el-select v-model="form.cpp_duration" size="small" style="width: 82px">
            <el-option :value="3" label="3s" />
            <el-option :value="4" label="4s" />
            <el-option :value="6" label="6s" />
          </el-select>
          <el-select v-model="form.aspect_ratio" size="small" style="width: 112px">
            <el-option value="16:9" label="16:9 Wide" />
            <el-option value="9:16" label="9:16 TikTok" />
          </el-select>
        </div>

        <div v-if="cppLoading && cppStyles.length === 0" class="cpp-grid-empty">
          Loading 630 C++ 3D styles...
        </div>
        <div v-else class="cpp-style-grid">
          <div
            v-for="st in cppStyles"
            :key="st.id"
            class="cpp-style-card"
            :class="{ active: form.cpp_style_id === st.id }"
            @click="selectCppStyle(st)"
          >
            <img :src="st.still" :alt="st.name" class="cpp-style-img" loading="lazy" />
            <div class="cpp-style-meta">
              <span class="cpp-style-id">#{{ st.id }}</span>
              <span class="cpp-style-name">{{ st.name }}</span>
            </div>
          </div>
        </div>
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
          style="margin-bottom: 8px"
        >
          <template #title>Blender 2.5D ready ({{ blenderStatus.blender_path }}) • Voiceover + CC0 Ambient + Be Vietnam Pro</template>
        </el-alert>

        <el-row v-if="blenderStatus && blenderStatus.ready" :gutter="10" style="margin-bottom: 4px">
          <el-col :span="14">
            <el-form-item label="Render Mode">
              <el-radio-group v-model="form.blender_mode" size="small" style="width: 100%">
                <el-radio-button value="preview">Fast Preview (Ken Burns + Voice)</el-radio-button>
                <el-radio-button value="full">Full 3D Anim (15→30fps)</el-radio-button>
              </el-radio-group>
            </el-form-item>
          </el-col>
          <el-col :span="10">
            <el-form-item label="Resolution">
              <el-select v-model="form.blender_res" size="small" style="width: 100%">
                <el-option value="540x960" label="540×960 (Fast on M1)" />
                <el-option value="1080x1920" label="1080×1920 (Full HD)" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
      </template>

      <!-- Vietnamese Scenery & Props Pack (Method 2: native Canvas2D engine) -->
      <el-row v-if="mode === 'cartoon_cast'" :gutter="10" style="margin-bottom: 4px">
        <el-col :span="24">
          <el-form-item label="VN Scenery & Props (0đ · auto-detected by ✨ Auto-Cast)" style="margin-bottom: 0">
            <el-select
              v-model="form.ccs_props"
              multiple
              collapse-tags
              collapse-tags-tooltip
              clearable
              size="small"
              style="width: 100%"
              placeholder="Select props (or click ✨ Auto-Cast to detect from script)"
            >
              <el-option value="starfruit" label="🌳 Cây khế vàng (starfruit)" />
              <el-option value="bamboo" label="🎋 Lũy tre xanh (bamboo)" />
              <el-option value="cottage" label="🏠 Nhà tranh cổ (cottage)" />
              <el-option value="lanterns" label="🏮 Đèn lồng hội (lanterns)" />
              <el-option value="temple" label="⛩️ Đình / chùa mái cong (temple)" />
            </el-select>
          </el-form-item>
        </el-col>
      </el-row>

      <!-- Common title & channel -->
      <el-row :gutter="12">
        <el-col :span="mode === 'cartoon_cast' || mode === 'blender_25d' || mode === 'cpp_3d' ? 24 : 14">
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
      <el-row v-if="mode === 'remotion_vector'" :gutter="10" align="middle" style="margin-bottom: 4px">
        <el-col :span="16">
          <el-form-item label="Art Style" style="margin-bottom: 0">
            <el-radio-group v-model="form.visual_style" size="small" style="width: 100%">
              <el-radio-button value="pastel">Cute Pastel</el-radio-button>
              <el-radio-button value="storybook">Storybook</el-radio-button>
              <el-radio-button value="comic_doodle">Comic Doodle</el-radio-button>
              <el-radio-button value="explainer_graphic">Explainer 2D</el-radio-button>
              <el-radio-button value="vn_comic_2d">VN Comic 2D</el-radio-button>
              <el-radio-button value="science_explainer">Science 2D</el-radio-button>
              <el-radio-button value="maternity_2d">Mẹ Bầu 2D</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </el-col>
        <el-col :span="4" style="padding-top: 18px">
          <el-checkbox v-model="form.camera_25d" :disabled="form.visual_style === 'explainer_graphic' || form.visual_style === 'vn_comic_2d' || form.visual_style === 'science_explainer' || form.visual_style === 'maternity_2d'">2.5D Cam</el-checkbox>
        </el-col>
        <el-col :span="4" style="padding-top: 18px">
          <el-checkbox v-model="form.word_pop_caption" :disabled="form.visual_style === 'explainer_graphic' || form.visual_style === 'vn_comic_2d' || form.visual_style === 'science_explainer' || form.visual_style === 'maternity_2d'">Word-Pop</el-checkbox>
        </el-col>
      </el-row>

      <!-- Free Vietnamese Voice + instant preview (ALL 5 modes) -->
      <el-row :gutter="10" align="bottom" style="margin-bottom: 4px">
        <el-col :span="mode === 'remotion_vector' ? 12 : 17">
          <el-form-item label="Voice (Free 0đ)" style="margin-bottom: 0">
            <el-select v-model="form.voice" size="small" style="width: 100%" @change="playVoicePreview">
              <el-option
                v-for="v in VOICE_OPTIONS"
                :key="v.value"
                :value="v.value"
                :label="v.label"
              />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="mode === 'remotion_vector' ? 4 : 7" style="padding-bottom: 1px">
          <el-button
            size="small"
            style="width: 100%"
            :type="previewPlaying ? 'warning' : 'default'"
            @click="toggleVoicePreview"
          >
            {{ previewPlaying ? '⏹ Stop' : '▶ Nghe thử' }}
          </el-button>
        </el-col>
        <el-col v-if="mode === 'remotion_vector'" :span="8">
          <el-form-item label="Speech Speed" style="margin-bottom: 0">
            <el-select v-model="form.voice_rate" size="small" style="width: 100%">
              <el-option value="+0%" label="Bình thường (+0%)" />
              <el-option value="+8%" label="TikTok chuẩn (+8%)" />
              <el-option value="+14%" label="Nhanh (+14%)" />
            </el-select>
          </el-form-item>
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
      <el-form-item :required="mode !== 'cpp_3d'" class="script-form-item">
        <template #label>
          <span class="script-label-text">
            {{
              mode === "cartoon_cast"
                ? `Script (Vietnamese · optional: ${ccsSpeakerHint})`
                : mode === "cpp_3d"
                  ? "Optional Voiceover & Caption (Vietnamese · leave blank for pure 3D B-roll + CC0 ambient)"
                  : "Script (Vietnamese · optional: Mẹ Thỏ: / Bà Nội:)"
            }}
          </span>
          <el-button
            v-if="mode === 'remotion_vector'"
            size="small"
            text
            type="warning"
            class="sample-btn"
            :loading="cloneAnalyzing"
            @click="triggerCloneUpload"
          >
            📹 Clone Video (Vector)
          </el-button>
          <input
            ref="cloneFileInput"
            type="file"
            accept="video/mp4,video/quicktime,video/webm,.mkv"
            style="display: none"
            @change="handleCloneFileSelected"
          />
          <el-button
            v-if="mode === 'cartoon_cast'"
            size="small"
            text
            type="success"
            class="sample-btn"
            :loading="autoDirectLoading"
            :disabled="!form.script.trim() || form.script.trim().length < 6"
            @click="runAutoDirect"
          >
            ✨ Auto-Cast
          </el-button>
          <el-button
            v-if="mode === 'remotion_vector' || mode === 'cartoon_cast' || mode === 'blender_25d' || mode === 'cpp_3d'"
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
          :rows="mode === 'cpp_3d' || mode === 'remotion_vector' ? 2 : 3"
          :placeholder="
            mode === 'remotion_vector'
              ? 'Each sentence becomes an animated scene with crisp vector SVG Mẹ Thỏ, feminine Bé Thỏ, and Bà Nội, Vietnamese Edge TTS (vi-VN-HoaiMyNeural), warm kalimba BGM (-15 LUFS), and Be Vietnam Pro captions.'
              : 'Paste your script here. AI will extract characters, reuse matching library sheets, generate scenes & frames, synthesize Vietnamese Edge TTS voiceover, render Be Vietnam Pro captions, mix ducked BGM, and export a final MP4.'
          "
        />
      </el-form-item>

      <div v-if="mode === 'remotion_vector'" class="vector-note">
        ✓ Vector / Sprite • {{ form.visual_style === 'storybook' ? 'Storybook Pastel (15 PNG Cutouts + Blink + Lip-sync)' : form.visual_style === 'maternity_2d' ? 'Mẹ Bầu 2D (5 Soft-Cel Poses + -14 LUFS)' : form.visual_style === 'science_explainer' ? 'Science 2D (Articulated Lab Host + Atom/Prism + -14 LUFS)' : form.visual_style === 'vn_comic_2d' ? 'VN Comic 2D (Chợ Nổi · Tạp Hoá · Hẻm Sài Gòn · CC0 SFX · -14 LUFS)' : form.visual_style === 'explainer_graphic' ? 'Explainer 2D (Tilted Pills + CC0 SFX)' : form.visual_style === 'comic_doodle' ? 'Comic Doodle 8fps' : 'Cute Pastel v4' }} • 0 đ • 1080×1920 30fps
        <span v-if="cloneRefSummary" style="margin-left: 8px; color: #0284c7; font-weight: 600">
          | {{ cloneRefSummary }}
        </span>
      </div>
      <div v-if="mode === 'remotion_vector' && cloneRefCuts.length > 0" style="display:flex;gap:6px;overflow-x:auto;margin-top:6px;padding-bottom:2px">
        <div
          v-for="cut in cloneRefCuts"
          :key="'ref-' + cut.cut_number"
          style="flex:0 0 auto;border:1px solid #cbd5e1;border-radius:6px;padding:3px;background:#f8fafc;text-align:center;font-size:10px"
        >
          <img
            v-if="cut.thumbnail_url"
            :src="cut.thumbnail_url"
            alt="ref cut"
            style="display:block;width:54px;height:72px;object-fit:cover;border-radius:4px"
          />
          <div style="margin-top:2px;color:#334155"><b>#{{ cut.cut_number }}</b> {{ cut.time_range }}</div>
        </div>
      </div>
      <div v-else-if="mode === 'cartoon_cast'" class="vector-note">
        {{ autoDirectSummary || `✓ Cartoon Cast Studio (CCS-FREE-1) • ${ccsStatus?.cast_count || 167} chars • ${ccsStatus?.sfx_types || 131} CC0 SFX • Painted 2D + Joint Gate • Free` }}
        <el-button
          v-if="autoDirectCuts.length > 0"
          size="small"
          text
          type="primary"
          style="margin-left: 8px; padding: 0 4px"
          @click="showAutoPlan = !showAutoPlan"
        >
          {{ showAutoPlan ? 'Hide Storyboard' : `View ${autoDirectCuts.length}-Cut Storyboard` }}
        </el-button>
      </div>
      <div v-if="mode === 'cartoon_cast' && showAutoPlan && autoDirectCuts.length > 0" class="auto-plan-box">
        <div v-if="autoDirectContracts" class="contract-strip">
          <span v-for="c in autoDirectContracts.characters" :key="c.code" class="contract-chip">
            <b>{{ c.code }}</b> {{ c.name }} → {{ c.id }}
          </span>
          <span v-for="s in autoDirectContracts.scenes" :key="s.code" class="contract-chip scene-chip">
            <b>{{ s.code }}</b> {{ s.theme }} · {{ s.lighting }}
          </span>
          <span v-for="p in autoDirectContracts.props" :key="p.code" class="contract-chip prop-chip">
            <b>{{ p.code }}</b> {{ p.name }}
          </span>
          <el-button
            size="small"
            type="success"
            style="margin-left: auto"
            :loading="running"
            :disabled="running"
            @click="renderAllAutoCuts"
          >
            🎬 Render All Cuts ({{ autoDirectCuts.length }})
          </el-button>
        </div>
        <div class="cut-table-wrap">
          <table class="cut-table">
            <thead>
              <tr>
                <th>Time</th>
                <th>Shot / Camera</th>
                <th>Start→Mid→End</th>
                <th>Cast / Props</th>
                <th>Dialogue / SFX</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="cut in autoDirectCuts" :key="cut.cut_number">
                <td class="nowrap">
                  <b>#{{ cut.cut_number }}</b><br />{{ cut.time_range }}
                  <img
                    v-if="cut.thumbnail_url"
                    :src="cut.thumbnail_url"
                    alt="ref"
                    style="display:block;width:64px;height:36px;object-fit:cover;border-radius:4px;margin-top:4px"
                  />
                </td>
                <td>{{ cut.shot_camera }}<br /><span class="muted">{{ cut.scene_code }} ({{ cut.theme }})</span></td>
                <td>{{ cut.start_mid_end }}</td>
                <td>{{ (cut.char_codes || []).join(', ') }}<br /><span class="muted">{{ (cut.props || []).join(', ') || '—' }}</span></td>
                <td>{{ cut.action }}<br /><span class="muted">{{ cut.sfx_hint }}</span></td>
                <td class="nowrap">
                  <el-button size="small" type="primary" plain @click="applyAutoCut(cut)">Use Cut</el-button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-else-if="mode === 'cpp_3d'" class="vector-note">
        ✓ MIT C++ 3D Styles • #{{ form.cpp_style_id }} {{ selectedCppStyleName }} • Pure CPU C++20 (Apple clang++) • {{ form.cpp_duration }}s • 0 đ
      </div>
      <div v-else-if="mode === 'blender_25d'" class="vector-note">
        ✓ Blender 5.3 • {{ form.blender_mode === 'full' ? 'Full 3D Camera (15→30fps)' : 'Fast Ken Burns (~1 min)' }} • Edge TTS + Captions • 0 đ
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

    <!-- History panel -->
    <div v-else-if="!running && !result && viewTab === 'history'" class="history-panel">
      <div class="history-toolbar">
        <el-radio-group v-model="historyScope" size="small">
          <el-radio-button value="current">This Tab ({{ currentModeHistoryCount }})</el-radio-button>
          <el-radio-button value="all">All Tabs ({{ historyItems.length }})</el-radio-button>
        </el-radio-group>
        <el-button size="small" :loading="historyLoading" @click="fetchHistory">Refresh</el-button>
      </div>

      <div v-if="historyLoading && historyItems.length === 0" class="history-empty">
        Loading history...
      </div>
      <div v-else-if="filteredHistory.length === 0" class="history-empty">
        No videos created in this tab yet. Switch to <strong>Create</strong> to render your first video.
      </div>
      <div v-else class="history-list">
        <div v-for="item in filteredHistory" :key="item.id" class="history-card">
          <div class="history-thumb-box" @click="item.file_exists ? watchHistoryItem(item) : null">
            <video
              v-if="item.file_exists && item.video_url"
              :src="`${item.video_url}#t=1.2`"
              muted
              preload="metadata"
              playsinline
              class="history-thumb-media"
            />
            <img
              v-else
              :src="getModePreviewImg(item.mode, item.visual_style)"
              class="history-thumb-media history-thumb-dim"
              alt="Preview"
            />
            <span v-if="item.file_exists" class="history-play-badge">▶</span>
          </div>

          <div class="history-body">
            <div class="history-head">
              <strong class="history-title">{{ item.title || fallbackTitle(item) }}</strong>
              <el-tag size="small" :type="statusTagType(item)" effect="dark">
                {{ statusLabel(item) }}
              </el-tag>
            </div>

            <div class="history-meta">
              <span>{{ modeLabel(item.mode, item.visual_style) }}</span>
              <span v-if="item.resolution">• {{ item.resolution }}</span>
              <span v-if="item.total_duration_sec">• {{ Number(item.total_duration_sec).toFixed(1) }}s</span>
              <span v-if="item.shot_count">• {{ item.shot_count }} scene(s)</span>
              <span v-if="item.waveform_report?.audio_coverage_pct != null">
                • audio {{ Number(item.waveform_report.audio_coverage_pct).toFixed(0) }}%
              </span>
              <span>• {{ formatTime(item.created_at) }}</span>
            </div>

            <div v-if="item.script" class="history-script" :class="{ expanded: expandedIds[item.id] }">
              {{ item.script }}
            </div>
            <div v-else-if="item.error" class="history-error">
              {{ item.error }}
            </div>
            <div v-else class="history-script muted">
              (Script content wasn't saved for this older run.)
            </div>

            <div class="history-actions">
              <el-button
                v-if="item.file_exists && item.video_url"
                size="small"
                type="primary"
                @click="watchHistoryItem(item)"
              >
                Watch
              </el-button>
              <el-button size="small" @click="reuseHistoryItem(item)">Reuse</el-button>
              <el-button
                v-if="item.script"
                size="small"
                text
                @click="toggleExpand(item.id)"
              >
                {{ expandedIds[item.id] ? "Collapse" : "Full Script" }}
              </el-button>
              <el-button
                v-if="item.script"
                size="small"
                text
                @click="copyScript(item.script)"
              >
                Copy Script
              </el-button>
              <a
                v-if="item.file_exists && item.video_url"
                :href="item.video_url"
                target="_blank"
                download
                class="history-dl-link"
              >
                MP4
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Progress view -->
    <div v-else-if="running" class="progress-panel">
      <el-progress :percentage="progress" :stroke-width="14" striped striped-flow />
      <p class="stage-message">{{ stageMessage }}</p>
      <p class="stage-hint">
        <template v-if="mode === 'remotion_vector'">
          Auto-splitting beats → Vietnamese Edge TTS (vi-VN-HoaiMyNeural) + Kalimba BGM → Remotion 1080×1920 Vector SVG Render → Waveform Check.
        </template>
        <template v-else-if="mode === 'cpp_3d'">
          Extracting C++20 style #{{ form.cpp_style_id }} → compiling with Apple clang++ → rendering real 3D frames → FFmpeg + optional Vietnamese voiceover.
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
                  : result.mode === "cpp_3d"
                    ? `C++ 3D Style #${result.style_id || ''} (${result.style_name || 'MIT'})`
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
        <div v-if="result.title"><strong>Title:</strong> {{ result.title }}</div>
        <div v-if="result.script" class="result-script-box">{{ result.script }}</div>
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
      <template v-if="!running && !result && viewTab === 'create'">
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
                  : mode === "cpp_3d"
                    ? `Render Style #${form.cpp_style_id}`
                    : "Generate Full Video"
          }}
        </el-button>
      </template>
      <template v-else-if="!running && !result && viewTab === 'history'">
        <el-button @click="viewTab = 'create'">Back to Create</el-button>
        <el-button type="primary" @click="emit('update:modelValue', false)">Close</el-button>
      </template>
      <template v-else-if="running">
        <el-button disabled>Rendering...</el-button>
      </template>
      <template v-else>
        <el-button @click="backFromResult">{{ cameFromHistory ? "Back to History" : "New Video" }}</el-button>
        <el-button type="primary" @click="emit('update:modelValue', false)">Done</el-button>
      </template>
    </template>
  </el-dialog>

  <!-- Zoom lightbox for engine example preview -->
  <el-dialog
    v-model="zoomPreview"
    :title="activePreview.title"
    width="520px"
    append-to-body
    align-center
    class="preview-zoom-dialog"
  >
    <img :src="activePreview.img" :alt="activePreview.title" class="zoom-preview-img" />
    <p class="zoom-preview-caption">{{ activePreview.desc }}</p>
  </el-dialog>

  <!-- Full 167 Cartoon Cast Contact Sheet lightbox -->
  <el-dialog
    v-model="showContactSheet"
    :title="`Cartoon Cast Studio — All ${ccsCastTotal} Characters`"
    width="920px"
    append-to-body
    align-center
    class="preview-zoom-dialog"
  >
    <img
      :src="CCS_CONTACT_SHEET_URL"
      alt="All 167 Cartoon Cast Studio characters"
      class="zoom-preview-img"
      style="max-height: 76vh"
    />
    <p class="zoom-preview-caption">
      Browse character visuals here, then search by name or category in the Cast selector (1 to 6 characters per scene).
    </p>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from "vue";
import { useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import request from "@/utils/request";

const props = defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  (e: "update:modelValue", value: boolean): void;
  (e: "completed"): void;
}>();

const router = useRouter();
const mode = ref<"remotion_vector" | "cartoon_cast" | "blender_25d" | "cpp_3d" | "ai_storyboard">("remotion_vector");
const viewTab = ref<"create" | "history">("create");
const historyScope = ref<"current" | "all">("current");
const historyItems = ref<any[]>([]);
const historyLoading = ref(false);
const expandedIds = ref<Record<string, boolean>>({});
const zoomPreview = ref(false);
const cameFromHistory = ref(false);
const blenderStatus = ref<any>(null);
const ccsStatus = ref<any>(null);
const cppStatus = ref<any>(null);
const cppQuery = ref("");
const cppFamily = ref("all");
const cppFamilies = ref<{ family: string; count: number }[]>([]);
const cppStyles = ref<any[]>([]);
const cppLoading = ref(false);
let cppSearchTimer: number | null = null;

const selectedCppStyle = computed(() =>
  cppStyles.value.find((s) => s.id === form.value.cpp_style_id) || null,
);
const selectedCppStyleName = computed(() =>
  selectedCppStyle.value?.name || "Wet streets at night",
);

const loadCppStyles = async () => {
  cppLoading.value = true;
  try {
    const q = encodeURIComponent(cppQuery.value.trim());
    const fam = encodeURIComponent(cppFamily.value || "all");
    const res: any = await request.get(`/pipeline/cpp3d/styles?q=${q}&family=${fam}&limit=80`);
    if (res?.families) cppFamilies.value = res.families;
    cppStyles.value = res?.items || [];
  } catch {
    cppStyles.value = [];
  } finally {
    cppLoading.value = false;
  }
};

const debouncedLoadCppStyles = () => {
  if (cppSearchTimer !== null) window.clearTimeout(cppSearchTimer);
  cppSearchTimer = window.setTimeout(loadCppStyles, 250);
};

const selectCppStyle = (st: any) => {
  form.value.cpp_style_id = st.id;
  if (!form.value.title.trim() || form.value.title.startsWith("C++ 3D #")) {
    form.value.title = `C++ 3D #${st.id} — ${st.name}`;
  }
};

const getModePreviewImg = (m: string, visualStyle?: string) => {
  if (m === "remotion_vector") {
    if (visualStyle === "storybook") return "/previews/remotion_storybook.jpg";
    if (visualStyle === "maternity_2d") return "/previews/maternity_2d.jpg";
    if (visualStyle === "science_explainer") return "/previews/science_2d.jpg";
    if (visualStyle === "vn_comic_2d") return "/previews/vn_comic_2d.jpg";
    if (visualStyle === "explainer_graphic") return "/previews/remotion_explainer.jpg";
    return visualStyle === "comic_doodle" ? "/previews/remotion_comic.jpg" : "/previews/remotion_pastel.jpg";
  }
  if (m === "cartoon_cast") return "/previews/cartoon_cast.jpg";
  if (m === "blender_25d") return "/previews/blender_25d.jpg";
  if (m === "cpp_3d") return "/previews/cpp_3d.jpg";
  return "/previews/ai_storyboard.jpg";
};

const activePreview = computed(() => {
  if (mode.value === "remotion_vector") {
    if (form.value.visual_style === "storybook") {
      return {
        img: "/previews/remotion_storybook.jpg",
        title: "Thỏ's Little World — Storybook Pastel (Cutout)",
        cost: "0 đ / local",
        spec: "1080×1920 • 30fps",
        desc: "Hand-drawn pastel Mẹ Thỏ (8 poses), 1yo Bé Thỏ (5 poses) & Bà Nội (2 poses) with auto blink, breathing, head tilt & lip-sync.",
        chips: ["15 Hand-Drawn Sprites", "Auto Blink & Lip-sync", "2.5D Room", "Edge TTS"],
      };
    }
    if (form.value.visual_style === "explainer_graphic") {
      return {
        img: "/previews/remotion_explainer.jpg",
        title: "Explainer 2D — Bold-Ink Motion Graphic",
        cost: "0 đ / local",
        spec: "1080×1920 • 30fps",
        desc: "Two-part tilted headlines, chamfered callouts, cutaway diagrams, bridge metaphor, sunburst macro & phone chat CTA with CC0 SFX.",
        chips: ["8 Scene Blocks", "Single-Voice TTS", "CC0 SFX Hits", "30s Render"],
      };
    }
    if (form.value.visual_style === "comic_doodle") {
      return {
        img: "/previews/remotion_comic.jpg",
        title: "Thỏ's Little World — Comic Doodle 2.5D",
        cost: "0 đ / local",
        spec: "1080×1920 • 30fps",
        desc: "Bold #141414 hand-drawn outline (8fps line-boil), 2.5D room depth (window/shelf), expressive moods & word-pop captions.",
        chips: ["Vector SVG", "2.5D Parallax", "Lip-sync 30fps", "Edge TTS"],
      };
    }
    return {
      img: "/previews/remotion_pastel.jpg",
      title: "Thỏ's Little World — Cute Pastel Vector",
      cost: "0 đ / local",
      spec: "1080×1920 • 30fps",
      desc: "Crisp pastel SVG characters (Mẹ Thỏ, Bé Thỏ, Bà Nội), 2-joint arms, real lip-sync, topic props & Vietnamese captions.",
      chips: ["Vector SVG", "4 Channel Presets", "Lip-sync 30fps", "Kalimba BGM"],
    };
  }
  if (mode.value === "cartoon_cast") {
    return {
      img: "/previews/cartoon_cast.jpg",
      title: "Cartoon Cast Studio (CCS-FREE-1)",
      cost: "0 đ / offline",
      spec: "1080×1920 • 24fps",
      desc: "167 ready-made hand-drawn characters on painted sunset/morning/night town sets, rim lighting, cast shadows & real CC0 SFX.",
      chips: ["167 Characters", "131 SFX Types", "Joint Gate", "No Internet Needed"],
    };
  }
  if (mode.value === "cpp_3d") {
    const st = selectedCppStyle.value;
    return {
      img: `/api/v1/pipeline/cpp3d/still/${form.value.cpp_style_id}`,
      title: `C++ 3D #${form.value.cpp_style_id} — ${st?.name || "Wet streets at night"}`,
      cost: "0 đ / MIT",
      spec: `${form.value.aspect_ratio} • 24fps • CPU`,
      desc: st
        ? `${st.family}${st.mood ? " • " + st.mood : ""}${st.light ? " • " + st.light : ""}. Real procedural C++20 3D compiled with Apple clang++.`
        : "630 MIT-licensed procedural C++20 3D styles compiled locally with Apple clang++ (no GPU or API cost).",
      chips: ["630 Styles", "MIT License", "Pure CPU C++20", "Optional VN Voice"],
    };
  }
  if (mode.value === "blender_25d") {
    return {
      img: "/previews/blender_25d.jpg",
      title: "Blender 2.5D Staging (20-shot preview)",
      cost: "0 đ / local",
      spec: "Blender 5.x • 3D",
      desc: "Real 3D rooms (attic / soundstage / street), Freestyle outlines & moving cameras. Requires ~5 GB free disk + Blender install.",
      chips: ["Real 3D Camera", "Freestyle Lines", "20-Shot Template"],
    };
  }
  return {
    img: "/previews/ai_storyboard.jpg",
    title: "AI Storyboard & Illustrated Frames",
    cost: "API Image/LLM",
    spec: "9:16 or 16:9",
    desc: "Auto-extracts characters, reuses Character Library sheets, generates illustrated frames, Edge TTS voiceover & ducked BGM.",
    chips: ["Auto Character Extract", "Library Reuse", "FFmpeg + SRT"],
  };
});

const fetchHistory = async () => {
  historyLoading.value = true;
  try {
    const res: any = await request.get("/tasks/history?mode=all&limit=50");
    historyItems.value = res?.items || [];
  } catch {
    historyItems.value = [];
  } finally {
    historyLoading.value = false;
  }
};

const currentModeHistoryCount = computed(
  () => historyItems.value.filter((it) => it.mode === mode.value).length,
);

const filteredHistory = computed(() => {
  if (historyScope.value === "all") return historyItems.value;
  return historyItems.value.filter((it) => it.mode === mode.value);
});

const openHistoryView = () => {
  viewTab.value = "history";
  fetchHistory();
};

const modeLabel = (m: string, visualStyle?: string) => {
  if (m === "remotion_vector") {
    if (visualStyle === "storybook") return "Vector • Storybook";
    if (visualStyle === "maternity_2d") return "Vector • Mẹ Bầu 2D";
    if (visualStyle === "science_explainer") return "Vector • Science 2D";
    if (visualStyle === "vn_comic_2d") return "Vector • VN Comic 2D";
    if (visualStyle === "explainer_graphic") return "Vector • Explainer 2D";
    return visualStyle === "comic_doodle" ? "Vector • Comic Doodle" : "Vector • Pastel";
  }
  if (m === "cartoon_cast") return "Cartoon Cast";
  if (m === "blender_25d") return "Blender 2.5D";
  if (m === "cpp_3d") return "C++ 3D";
  return "AI Storyboard";
};

const fallbackTitle = (item: any) => {
  if (item.video_url) {
    const parts = item.video_url.split("/");
    return parts[parts.length - 1];
  }
  return `${modeLabel(item.mode, item.visual_style)} run`;
};

const statusTagType = (item: any) => {
  if (item.status === "failed") return "danger";
  if (item.status === "processing" || item.status === "pending") return "warning";
  if (!item.file_exists && item.video_url) return "info";
  return "success";
};

const statusLabel = (item: any) => {
  if (item.status === "failed") return "Failed";
  if (item.status === "processing" || item.status === "pending") return "Running";
  if (!item.file_exists && item.video_url) return "File deleted";
  return "Completed";
};

const formatTime = (iso?: string) => {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getDate())}/${pad(d.getMonth() + 1)} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

const toggleExpand = (id: string) => {
  expandedIds.value[id] = !expandedIds.value[id];
};

const copyScript = async (text: string) => {
  try {
    await navigator.clipboard.writeText(text);
    ElMessage.success("Script copied");
  } catch {
    ElMessage.warning("Could not access clipboard");
  }
};

const watchHistoryItem = (item: any) => {
  cameFromHistory.value = true;
  result.value = item;
};

const reuseHistoryItem = (item: any) => {
  mode.value = item.mode;
  viewTab.value = "create";
  cameFromHistory.value = false;
  if (item.title) form.value.title = item.title;
  if (item.script) form.value.script = item.script;
  if (item.hook_top) form.value.hook_top = item.hook_top;
  if (item.hook_main) form.value.hook_main = item.hook_main;
  if (item.channel_name) form.value.channel_name = item.channel_name;
  if (item.channel_preset) form.value.channel_preset = item.channel_preset;
  if (item.topic_prop) form.value.topic_prop = item.topic_prop;
  if (item.cta_mode) form.value.cta_mode = item.cta_mode;
  if (item.visual_style) form.value.visual_style = item.visual_style;
  if (item.voice) form.value.voice = item.voice;
  if (item.voice_rate) form.value.voice_rate = item.voice_rate;
  if (typeof item.camera_25d === "boolean") form.value.camera_25d = item.camera_25d;
  if (typeof item.word_pop_caption === "boolean") form.value.word_pop_caption = item.word_pop_caption;
  if (Array.isArray(item.characters) && item.characters.length > 0) {
    form.value.characters = [...item.characters].slice(0, 6);
  } else if (item.char_left || item.char_right) {
    const arr = [item.char_left, item.char_right].filter(Boolean);
    if (arr.length > 0) form.value.characters = arr;
  }
  if (item.theme) form.value.ccs_theme = item.theme;
  if (item.style_id) form.value.cpp_style_id = Number(item.style_id);
  if (item.style) form.value.style = item.style;
  if (item.resolution === "1920x1080") form.value.aspect_ratio = "16:9";
  else if (item.resolution === "1080x1920") form.value.aspect_ratio = "9:16";
  onModeChange(item.mode);
  ElMessage.success("Loaded settings & script into editor");
};

const backFromResult = () => {
  result.value = null;
  progress.value = 0;
  stageMessage.value = "";
  if (cameFromHistory.value) {
    cameFromHistory.value = false;
    viewTab.value = "history";
    fetchHistory();
  }
};

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      fetchHistory();
      if (mode.value === "cartoon_cast" && !ccsStatus.value) onModeChange("cartoon_cast");
      if (mode.value === "blender_25d" && !blenderStatus.value) onModeChange("blender_25d");
    }
  },
  { immediate: true },
);

const SLOT_LETTERS = ["A", "B", "C", "D", "E", "F"];
const SLOT_COLORS = ["#ff9a62", "#7fe0b8", "#7dd3fc", "#fde047", "#f9a8d4", "#c4b5fd"];
const CCS_CONTACT_SHEET_URL = "/api/v1/pipeline/cartoon-cast/contact-sheet";
const showContactSheet = ref(false);
const ccsCastGroups = ref<{ category: string; items: { id: string; label: string; category: string; preview: string }[] }[]>([
  {
    category: "Popular",
    items: [
      { id: "clerk", label: "Clerk", category: "People", preview: "/api/v1/pipeline/cartoon-cast/preview/clerk" },
      { id: "grandma_modern", label: "Grandma Modern", category: "People", preview: "/api/v1/pipeline/cartoon-cast/preview/grandma_modern" },
      { id: "doctor_old", label: "Doctor Old", category: "People", preview: "/api/v1/pipeline/cartoon-cast/preview/doctor_old" },
      { id: "pilot", label: "Pilot", category: "People", preview: "/api/v1/pipeline/cartoon-cast/preview/pilot" },
    ],
  },
]);
const ccsCastTotal = computed(() =>
  ccsCastGroups.value.reduce((acc, g) => acc + g.items.length, 0) || ccsStatus.value?.cast_count || 167,
);
const ccsSpeakerHint = computed(() =>
  form.value.characters.map((_, i) => `${SLOT_LETTERS[i]}:`).join(" / "),
);

const addCastMember = () => {
  if (form.value.characters.length >= 6) return;
  const pool = ccsCastGroups.value.flatMap((g) => g.items.map((x) => x.id));
  const next = pool.find((id) => !form.value.characters.includes(id)) || "doctor_old";
  form.value.characters.push(next);
};

const removeCastMember = (idx: number) => {
  if (form.value.characters.length <= 1) return;
  form.value.characters.splice(idx, 1);
};

const loadCCSCast = async () => {
  try {
    const res: any = await request.get("/pipeline/cartoon-cast/cast");
    if (res?.groups?.length) {
      ccsCastGroups.value = res.groups;
    }
  } catch {
    // Keep starter fallback options if offline
  }
};

const onModeChange = async (val: string) => {
  if (val === "blender_25d" && !blenderStatus.value) {
    try {
      blenderStatus.value = await request.get("/pipeline/blender25d/status");
    } catch {
      blenderStatus.value = { ready: false };
    }
  } else if (val === "cartoon_cast") {
    if (!ccsStatus.value) {
      try {
        ccsStatus.value = await request.get("/pipeline/cartoon-cast/status");
      } catch {
        ccsStatus.value = { ready: false };
      }
    }
    if (ccsCastTotal.value < 10) {
      loadCCSCast();
    }
  } else if (val === "cpp_3d") {
    if (!cppStatus.value) {
      try {
        cppStatus.value = await request.get("/pipeline/cpp3d/status");
      } catch {
        cppStatus.value = { ready: false };
      }
    }
    if (cppStyles.value.length === 0) {
      loadCppStyles();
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

const VOICE_OPTIONS = [
  { value: "vieneu:truc_ly", label: "VieNeu — Trúc Ly (Nữ · Bắc · tự nhiên · Offline)", preview: "/voice_previews/vieneu_truc_ly.mp3" },
  { value: "vieneu:ngoc_huyen", label: "VieNeu — Ngọc Huyền (Nữ · Bắc · tự nhiên · Offline)", preview: "/voice_previews/vieneu_ngoc_huyen.mp3" },
  { value: "vieneu:my_duyen", label: "VieNeu — Mỹ Duyên (Nữ · Nam · đọc truyện · Offline)", preview: "/voice_previews/vieneu_my_duyen.mp3" },
  { value: "vieneu:adam_bua", label: "VieNeu — Adam bựa (Nam · Bắc · hài hước · Offline)", preview: "/voice_previews/vieneu_adam_bua.mp3" },
  { value: "vi-VN-HoaiMyNeural", label: "Hoài My — Nữ (Edge Neural · ấm)", preview: "/voice_previews/edge_hoaimy.mp3" },
  { value: "vi-VN-NamMinhNeural", label: "Nam Minh — Nam (Edge Neural · rõ)", preview: "/voice_previews/edge_namminh.mp3" },
  { value: "omnivoice:mom_warm", label: "OmniVoice — Nữ trẻ trung tính (Local M1)", preview: "/voice_previews/ov_mom_warm.wav" },
  { value: "omnivoice:girl_high", label: "OmniVoice — Nữ trẻ cao, tươi (Local M1)", preview: "/voice_previews/ov_girl_high.wav" },
  { value: "omnivoice:mom_low", label: "OmniVoice — Mẹ trầm ấm (Local M1)", preview: "/voice_previews/ov_mom_low.wav" },
  { value: "omnivoice:male_dad", label: "OmniVoice — Nam rõ ràng (Local M1)", preview: "/voice_previews/ov_male_dad.wav" },
  { value: "macos:Linh", label: "Linh — Offline macOS (siêu nhanh)", preview: "/voice_previews/macos_linh.mp3" },
];

const previewPlaying = ref(false);
let previewAudio: HTMLAudioElement | null = null;

const stopVoicePreview = () => {
  if (previewAudio) {
    previewAudio.pause();
    previewAudio.currentTime = 0;
  }
  previewPlaying.value = false;
};

const playVoicePreview = () => {
  stopVoicePreview();
  const opt = VOICE_OPTIONS.find((v) => v.value === form.value.voice);
  if (!opt?.preview) return;
  previewAudio = new Audio(opt.preview);
  previewAudio.onended = () => {
    previewPlaying.value = false;
  };
  previewAudio.onerror = () => {
    previewPlaying.value = false;
  };
  previewPlaying.value = true;
  previewAudio.play().catch(() => {
    previewPlaying.value = false;
  });
};

const toggleVoicePreview = () => {
  if (previewPlaying.value) {
    stopVoicePreview();
  } else {
    playVoicePreview();
  }
};

const form = ref({
  title: "",
  channel_name: "Thỏ's Little World",
  channel_preset: "tho_little_world",
  topic_prop: "auto",
  cta_mode: "cta_follow" as "cta_cart" | "cta_follow",
  visual_style: "pastel" as "pastel" | "storybook" | "comic_doodle" | "explainer_graphic" | "vn_comic_2d" | "science_explainer" | "maternity_2d",
  voice: "vi-VN-HoaiMyNeural",
  voice_rate: "+8%",
  camera_25d: true,
  word_pop_caption: false,
  blender_mode: "preview" as "preview" | "full",
  blender_res: "540x960",
  cpp_style_id: 503,
  cpp_duration: 4,
  characters: ["clerk", "grandma_modern"] as string[],
  char_left: "clerk",
  char_right: "grandma_modern",
  ccs_theme: "sunset",
  ccs_props: [] as string[],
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

const canStart = computed(() => {
  if (form.value.title.trim().length === 0) return false;
  if (mode.value === "cpp_3d") return form.value.cpp_style_id >= 1 && form.value.cpp_style_id <= 630;
  return form.value.script.trim().length >= 10;
});

const autoDirectLoading = ref(false);
const autoDirectSummary = ref("");
const autoDirectCuts = ref<any[]>([]);
const autoDirectContracts = ref<any | null>(null);
const showAutoPlan = ref(false);
const cloneAnalyzing = ref(false);
const cloneFileInput = ref<HTMLInputElement | null>(null);
const cloneRefCuts = ref<any[]>([]);
const cloneRefSummary = ref("");

const triggerCloneUpload = () => {
  cloneFileInput.value?.click();
};

const handleCloneFileSelected = async (evt: Event) => {
  const input = evt.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = "";
  cloneAnalyzing.value = true;
  try {
    const fd = new FormData();
    fd.append("file", file);
    const res: any = await request.post("/pipeline/clone-video/analyze", fd, {
      headers: { "Content-Type": "multipart/form-data" },
    });
    const cuts = Array.isArray(res.storyboard_cuts) ? res.storyboard_cuts : [];
    cloneRefCuts.value = cuts;
    form.value.visual_style = "explainer_graphic";
    if (res.video?.orientation) form.value.aspect_ratio = res.video.orientation;
    if (!form.value.title && res.title_suggestion) form.value.title = res.title_suggestion;
    if (cuts.length > 0) {
      form.value.script = cuts
        .map((c: any) => String(c.dialogue || "").replace(/^[A-F]:\s*/, ""))
        .join("\n");
    }
    const v = res.video || {};
    cloneRefSummary.value = `📹 ${cuts.length} cuts (${v.width || '?'}×${v.height || '?'}, ${v.duration_sec || '?'}s) → Explainer 2D Vector`;
    ElMessage.success(`Analyzed ${cuts.length} cuts from ${file.name} & switched to Explainer 2D Vector!`);
  } catch (err: any) {
    ElMessage.error(err?.message || "Failed to analyze reference video");
  } finally {
    cloneAnalyzing.value = false;
  }
};

const applyAutoCut = (cut: any) => {
  if (Array.isArray(cut.characters) && cut.characters.length > 0) {
    form.value.characters = [...cut.characters];
    form.value.char_left = cut.characters[0] || "clerk";
    form.value.char_right = cut.characters[1] || "";
  }
  if (cut.theme) form.value.ccs_theme = cut.theme;
  if (Array.isArray(cut.props)) form.value.ccs_props = [...cut.props];
  if (cut.dialogue) form.value.script = cut.dialogue;
  ElMessage.success(`Loaded Cut #${cut.cut_number} (${cut.time_range}) into editor`);
};

const renderAllAutoCuts = async () => {
  if (!autoDirectCuts.value.length) return;
  running.value = true;
  progress.value = 3;
  stageMessage.value = `Starting ${autoDirectCuts.value.length}-cut Cartoon Cast render...`;
  result.value = null;
  try {
    const startRes: any = await request.post("/pipeline/cartoon-cast/multi-cut", {
      title: form.value.title || "Cartoon Cast Multi-Cut Movie",
      orientation: form.value.aspect_ratio,
      voice: form.value.voice,
      cuts: autoDirectCuts.value.map((cut: any) => ({
        cut_number: cut.cut_number,
        title: `${form.value.title || "Story"} - Cut ${cut.cut_number}`,
        theme: cut.theme,
        characters: cut.characters,
        props: cut.props || [],
        dialogue: cut.dialogue,
      })),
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
          cameFromHistory.value = false;
          result.value = parsed;
          fetchHistory();
          emit("completed");
          ElMessage.success(`Multi-cut movie rendered (${parsed.cut_count || autoDirectCuts.value.length} cuts)!`);
        } else if (task.status === "failed") {
          stopPolling();
          running.value = false;
          ElMessage.error(task.error || "Multi-cut render failed");
        }
      } catch (e: any) {
        stopPolling();
        running.value = false;
        ElMessage.error(e?.message || "Failed to poll multi-cut task");
      }
    }, 2500);
  } catch (err: any) {
    running.value = false;
    ElMessage.error(err?.message || "Failed to start multi-cut render");
  }
};

const runAutoDirect = async () => {
  if (!form.value.script || form.value.script.trim().length < 6) {
    ElMessage.warning("Paste a story or dialogue script first.");
    return;
  }
  autoDirectLoading.value = true;
  try {
    const res: any = await request.post("/pipeline/cartoon-cast/auto-direct", {
      script: form.value.script,
    });
    const chars = Array.isArray(res.characters) ? res.characters : [];
    if (chars.length > 0) {
      form.value.characters = chars.map((ch: any) => ch.id);
      form.value.char_left = form.value.characters[0] || "clerk";
      form.value.char_right = form.value.characters[1] || "";
    }
    if (res.theme) form.value.ccs_theme = res.theme;
    if (res.voice) form.value.voice = res.voice;
    if (Array.isArray(res.props)) form.value.ccs_props = res.props;
    if (!form.value.title && res.title_suggestion) form.value.title = res.title_suggestion;
    if (res.formatted_script) form.value.script = res.formatted_script;
    autoDirectCuts.value = Array.isArray(res.storyboard_cuts) ? res.storyboard_cuts : [];
    autoDirectContracts.value = res.asset_contracts || null;
    if (autoDirectCuts.value.length > 0) showAutoPlan.value = true;
    const summaryPairs = chars.map((ch: any) => `${ch.slot}:${ch.name}→${ch.id}`).join(" · ");
    const propText = Array.isArray(res.props) && res.props.length ? ` • Props: ${res.props.join(", ")}` : "";
    autoDirectSummary.value = `✨ Auto-Cast (${chars.length}): ${summaryPairs} • Scene: ${res.theme}${propText} • Voice: ${res.voice}`;
    ElMessage.success(`Auto-Cast built ${autoDirectCuts.value.length}-cut storyboard & locked ${chars.length} character(s)!`);
  } catch (err: any) {
    ElMessage.error(err?.message || "Auto-Cast failed");
  } finally {
    autoDirectLoading.value = false;
  }
};

const loadSample = () => {
  if (mode.value === "cpp_3d") {
    form.value.cpp_style_id = 503;
    form.value.cpp_duration = 4;
    form.value.aspect_ratio = "16:9";
    form.value.title = "C++ 3D #503 — Phố đêm mưa phản chiếu";
    form.value.script = "Cơn mưa đêm vừa tạnh, ánh đèn tàu điện phản chiếu lấp lánh trên mặt đường ướt.";
    return;
  }
  if (mode.value === "blender_25d") {
    form.value.title = "Blender 2.5D — Đêm làm video 3D trong căn gác";
    form.value.blender_mode = "preview";
    form.value.blender_res = "540x960";
    form.value.script = [
      "Đêm khuya trên căn gác gỗ, ánh đèn bàn xanh hắt lên bàn phím laptop.",
      "Ngoài khung cửa sổ, cả thành phố đã lên đèn lấp lánh dưới bầu trời sao.",
      "Chỉ với vài dòng code Python và Blender, một bộ phim hoạt hình 2.5D hoàn chỉnh đã ra đời.",
    ].join("\n");
    return;
  }
  if (mode.value === "cartoon_cast") {
    form.value.title = "Cartoon Cast — Nhóm 3 người gặp bão";
    form.value.characters = ["clerk", "grandma_modern", "doctor_old"];
    form.value.ccs_theme = "sunset";
    form.value.script = [
      "A: Mọi người ơi, trời sắp đổ bão lớn rồi!",
      "B: Nhanh vào nhà đóng chặt cửa sổ lại đi các cháu!",
      "C: Tôi mang theo hộp thuốc và đèn pin dự phòng đây rồi!",
    ].join("\n");
    return;
  }
  if (mode.value === "remotion_vector" && form.value.visual_style === "explainer_graphic") {
    form.value.title = "Explainer 2D — Cắm sạc phải bẻ dây mới ăn?";
    form.value.hook_top = "Pin đúng vào, phải";
    form.value.hook_main = "BẺ DÂY?";
    form.value.script = [
      "Cắm pin vào rồi cứ phải bẻ dây mới ăn sạc? Coi chừng cổ dây!",
      "Trong khi sợi kia cắm vào vẫn ngon, sợi khác sạc đều tăm tắp.",
      "Vấn đề nằm đúng ngay khúc cổ dây sát đầu sạc này.",
      "Gập đi gập lại riết thì lõi đồng bên trong sẽ đứt gãy từng sợi.",
      "Bẻ vào chỉ ép hai đầu gãy chạm tạm nhau để dòng điện đi qua thôi.",
      "Thay mới đi, nhớ chọn loại dây có lớp dù bện ngoài bền hơn hẳn.",
      "Nhưng dây bền đến mấy cũng đừng bẻ gập thoải mái nhé.",
      "Gửi ngay clip này cho đứa bạn thân hay bẻ dây sạc giống vậy nha!",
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
            : mode.value === "cpp_3d"
              ? "/pipeline/cpp3d"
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
            voice: form.value.voice,
            voice_rate: form.value.voice_rate,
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
              characters: form.value.characters,
              char_left: form.value.characters[0] || "clerk",
              char_right: form.value.characters[1] || "",
              orientation: form.value.aspect_ratio,
              theme: form.value.ccs_theme,
              props: form.value.ccs_props,
              voice: form.value.voice,
            }
          : mode.value === "blender_25d"
          ? {
              title: form.value.title,
              script: form.value.script,
              render_mode: form.value.blender_mode,
              resolution: form.value.blender_res,
              voice: form.value.voice,
              render_stills: form.value.blender_mode !== "full",
            }
          : mode.value === "cpp_3d"
          ? {
              title: form.value.title,
              style_id: form.value.cpp_style_id,
              duration_sec: form.value.cpp_duration,
              orientation: form.value.aspect_ratio,
              voice: form.value.voice,
              script: form.value.script,
            }
          : {
            title: form.value.title,
            script: form.value.script,
            style: form.value.style,
            aspect_ratio: form.value.aspect_ratio,
            voice: form.value.voice,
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
          cameFromHistory.value = false;
          result.value = parsed;
          fetchHistory();
          emit("completed");
          ElMessage.success("Video rendered successfully!");
        } else if (task.status === "failed") {
          stopPolling();
          running.value = false;
          fetchHistory();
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
  cameFromHistory.value = false;
};

onUnmounted(stopPolling);
</script>

<style scoped lang="scss">
.studio-topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
  flex-wrap: nowrap;
}
.engine-tabs {
  display: inline-flex;
  flex-wrap: nowrap;
  flex-shrink: 0;
}
.engine-tabs :deep(.el-radio-button__inner) {
  padding: 8px 12px;
  font-size: 13px;
  white-space: nowrap;
}
.subview-switch {
  display: inline-flex;
  gap: 6px;
  flex-shrink: 0;
  white-space: nowrap;
}
.engine-preview-card {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 6px 10px;
  margin-bottom: 10px;
  border-radius: 10px;
  border: 1px solid #cbd5e1;
  background: #f1f5f9;
  color: #0f172a;
}
:global(.dark) .engine-preview-card {
  border-color: rgba(148, 163, 184, 0.25);
  background: rgba(30, 41, 59, 0.85);
  color: #f1f5f9;
}
.preview-thumb-wrap {
  position: relative;
  flex: 0 0 46px;
  height: 78px;
  border-radius: 6px;
  overflow: hidden;
  cursor: zoom-in;
  background: #0f172a;
  border: 1px solid rgba(255, 255, 255, 0.16);
  &.is-landscape {
    flex: 0 0 144px;
    height: 72px;
  }
}
.preview-thumb {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.preview-zoom-pill {
  position: absolute;
  right: 2px;
  bottom: 2px;
  font-size: 9px;
  font-weight: 700;
  padding: 1px 4px;
  border-radius: 999px;
  background: rgba(15, 23, 42, 0.85);
  color: #fff;
}
.preview-info {
  flex: 1;
  min-width: 0;
}
.preview-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.preview-title {
  font-weight: 700;
  font-size: 13px;
  color: #0f172a;
}
:global(.dark) .preview-title {
  color: #f8fafc;
}
.preview-desc {
  margin: 2px 0 4px;
  font-size: 11.5px;
  line-height: 1.35;
  color: #334155;
}
:global(.dark) .preview-desc {
  color: #cbd5e1;
}
.preview-meta-row {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.preview-chip {
  font-size: 10.5px;
  font-weight: 500;
  padding: 1px 7px;
  border-radius: 6px;
  background: #dbeafe;
  color: #1e3a8a;
}
:global(.dark) .preview-chip {
  background: rgba(56, 189, 248, 0.16);
  color: #bae6fd;
}
.history-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.history-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.history-empty {
  padding: 40px 16px;
  text-align: center;
  font-size: 13px;
  color: #64748b;
  border: 1px dashed #cbd5e1;
  border-radius: 10px;
}
:global(.dark) .history-empty {
  color: #94a3b8;
  border-color: rgba(148, 163, 184, 0.3);
}
.history-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 440px;
  overflow-y: auto;
  padding-right: 4px;
}
.history-card {
  display: flex;
  gap: 12px;
  padding: 10px;
  border-radius: 10px;
  border: 1px solid #cbd5e1;
  background: #f8fafc;
  color: #0f172a;
}
:global(.dark) .history-card {
  border-color: rgba(148, 163, 184, 0.22);
  background: rgba(30, 41, 59, 0.85);
  color: #f1f5f9;
}
.history-thumb-box {
  position: relative;
  flex: 0 0 60px;
  height: 102px;
  border-radius: 8px;
  overflow: hidden;
  background: #0f172a;
  cursor: pointer;
}
.history-thumb-media {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.history-thumb-dim {
  opacity: 0.45;
  filter: grayscale(0.4);
}
.history-play-badge {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  color: #fff;
  background: rgba(0, 0, 0, 0.32);
  text-shadow: 0 2px 8px rgba(0, 0, 0, 0.7);
}
.history-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.history-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.history-title {
  font-size: 13px;
  font-weight: 700;
  color: #0f172a;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
:global(.dark) .history-title {
  color: #f8fafc;
}
.history-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  font-size: 11px;
  color: #475569;
}
:global(.dark) .history-meta {
  color: #cbd5e1;
}
.history-script {
  font-size: 12px;
  line-height: 1.4;
  color: #334155;
  white-space: pre-wrap;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  &.expanded {
    display: block;
    -webkit-line-clamp: unset;
    max-height: 160px;
    overflow-y: auto;
    padding: 6px 8px;
    border-radius: 6px;
    background: #e2e8f0;
  }
  &.muted {
    opacity: 0.72;
    font-style: italic;
  }
}
:global(.dark) .history-script {
  color: #e2e8f0;
  &.expanded {
    background: rgba(15, 23, 42, 0.75);
  }
  &.muted {
    color: #94a3b8;
  }
}
.history-error {
  font-size: 11px;
  color: #dc2626;
  white-space: pre-wrap;
  word-break: break-word;
}
:global(.dark) .history-error {
  color: #fca5a5;
}
.history-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
  flex-wrap: wrap;
}
.history-dl-link {
  margin-left: auto;
  font-size: 12px;
  font-weight: 600;
  color: #2563eb;
  text-decoration: underline;
}
:global(.dark) .history-dl-link {
  color: #7dd3fc;
}
.result-script-box {
  max-height: 130px;
  overflow-y: auto;
  padding: 8px 10px;
  border-radius: 8px;
  background: #f1f5f9;
  border: 1px solid #cbd5e1;
  font-size: 12px;
  line-height: 1.45;
  white-space: pre-wrap;
  color: #0f172a;
}
:global(.dark) .result-script-box {
  background: rgba(15, 23, 42, 0.75);
  border-color: rgba(148, 163, 184, 0.25);
  color: #e2e8f0;
}
.zoom-preview-img {
  width: 100%;
  max-height: 68vh;
  object-fit: contain;
  border-radius: 8px;
  display: block;
  background: #0f172a;
}
.zoom-preview-caption {
  margin: 10px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: #475569;
}
:global(.dark) .preview-zoom-dialog .zoom-preview-caption {
  color: #cbd5e1;
}
.one-click-dialog :deep(.el-form-item) {
  margin-bottom: 6px;
}
.one-click-dialog :deep(.el-form-item__label) {
  padding-bottom: 1px;
  line-height: 1.25;
  font-size: 12.5px;
}
.one-click-dialog :deep(.el-dialog__header) {
  padding-bottom: 8px;
}
.one-click-dialog :deep(.el-dialog__body) {
  padding-top: 6px;
  padding-bottom: 6px;
}
.one-click-dialog :deep(.el-dialog__footer) {
  padding-top: 6px;
  padding-bottom: 10px;
}
.one-click-dialog :deep(.el-tag--success.el-tag--dark) {
  background-color: #15803d;
  border-color: #15803d;
  color: #fff;
}
.one-click-dialog :deep(.el-tag--danger.el-tag--dark) {
  background-color: #b91c1c;
  border-color: #b91c1c;
  color: #fff;
}
.one-click-dialog :deep(.el-tag--info.el-tag--dark) {
  background-color: #475569;
  border-color: #475569;
  color: #fff;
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
  padding: 2px 10px;
  font-weight: 600;
  border-radius: 6px;
  background: rgba(59, 130, 246, 0.16) !important;
  color: #2563eb !important;
}
:global(.dark) .sample-btn {
  background: rgba(96, 165, 250, 0.2) !important;
  color: #93c5fd !important;
}
.one-click-dialog :deep(.el-button--primary.is-disabled) {
  color: rgba(255, 255, 255, 0.85) !important;
  background-color: #475569 !important;
  border-color: #475569 !important;
}
.vector-note {
  font-size: 12px;
  padding: 5px 10px;
  border-radius: 8px;
  background: rgba(46, 158, 107, 0.16);
  color: #0f5132;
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

<style>
html.dark .one-click-dialog .engine-preview-card,
html.dark .one-click-dialog .history-card {
  background: rgba(30, 41, 59, 0.92) !important;
  border-color: rgba(148, 163, 184, 0.25) !important;
  color: #f1f5f9 !important;
}
html.dark .one-click-dialog .preview-title,
html.dark .one-click-dialog .history-title {
  color: #f8fafc !important;
}
html.dark .one-click-dialog .preview-desc,
html.dark .one-click-dialog .history-meta,
html.dark .one-click-dialog .history-script {
  color: #cbd5e1 !important;
}
html.dark .one-click-dialog .history-script.muted {
  color: #94a3b8 !important;
}
html.dark .one-click-dialog .history-script.expanded,
html.dark .one-click-dialog .result-script-box {
  background: rgba(15, 23, 42, 0.85) !important;
  border-color: rgba(148, 163, 184, 0.25) !important;
  color: #e2e8f0 !important;
}
html.dark .one-click-dialog .preview-chip {
  background: rgba(56, 189, 248, 0.16) !important;
  color: #bae6fd !important;
}
html.dark .one-click-dialog .history-error {
  color: #fca5a5 !important;
}
html.dark .one-click-dialog .history-dl-link {
  color: #7dd3fc !important;
}
html.dark .one-click-dialog .vector-note {
  background: rgba(46, 158, 107, 0.18) !important;
  color: #a7f3d0 !important;
}
html.dark .one-click-dialog .sample-btn {
  background: rgba(96, 165, 250, 0.22) !important;
  color: #bfdbfe !important;
}
html.dark .one-click-dialog .el-tag--success.el-tag--dark {
  background-color: #16a34a !important;
  border-color: #16a34a !important;
  color: #ffffff !important;
}
html.dark .one-click-dialog .el-tag--danger.el-tag--dark {
  background-color: #dc2626 !important;
  border-color: #dc2626 !important;
  color: #ffffff !important;
}
html.dark .one-click-dialog .el-tag--info.el-tag--dark {
  background-color: #475569 !important;
  border-color: #475569 !important;
  color: #f8fafc !important;
}
html.dark .one-click-dialog .engine-preview-card {
  padding: 5px 10px !important;
  margin-bottom: 8px !important;
}
html.dark .one-click-dialog .preview-thumb-wrap {
  height: 70px !important;
}
html.dark .one-click-dialog .el-form-item {
  margin-bottom: 6px !important;
}
html.dark .one-click-dialog .ccs-slot-pill {
  background: rgba(30, 41, 59, 0.9) !important;
  border-color: rgba(148, 163, 184, 0.28) !important;
}
html.dark .one-click-dialog .ccs-cast-title {
  color: #e2e8f0 !important;
}
html.dark .one-click-dialog .ccs-sheet-btn {
  color: #93c5fd !important;
}
.ccs-controls-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  flex-wrap: wrap;
}
.ccs-cast-header {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.ccs-cast-title {
  font-size: 12.5px;
  font-weight: 600;
  color: #334155;
}
.ccs-sheet-btn {
  font-weight: 600;
  padding: 2px 6px !important;
}
.ccs-env-selects {
  display: inline-flex;
  gap: 6px;
}
.ccs-cast-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 8px;
}
.ccs-slot-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 6px;
  border-radius: 8px;
  border: 1px solid #cbd5e1;
  background: #f1f5f9;
  width: calc(33.33% - 4px);
  min-width: 225px;
  box-sizing: border-box;
}
.ccs-slot-badge {
  flex: 0 0 18px;
  height: 18px;
  border-radius: 5px;
  font-size: 11px;
  font-weight: 800;
  color: #0f172a;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.ccs-slot-avatar {
  flex: 0 0 26px;
  width: 26px;
  height: 26px;
  border-radius: 5px;
  object-fit: cover;
  object-position: top;
  background: #0f172a;
}
.ccs-slot-select {
  flex: 1;
  min-width: 0;
}
.ccs-slot-rm {
  flex: 0 0 20px;
  padding: 0 !important;
  font-size: 15px !important;
  color: #94a3b8 !important;
}
.ccs-opt-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.ccs-opt-avatar {
  width: 22px;
  height: 22px;
  border-radius: 4px;
  object-fit: cover;
  object-position: top;
  background: #0f172a;
}
.ccs-opt-id {
  margin-left: auto;
  font-size: 10.5px;
  opacity: 0.6;
}
.cpp-filter-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;
}
.cpp-grid-empty {
  padding: 28px;
  text-align: center;
  font-size: 12px;
  color: #94a3b8;
  border: 1px dashed rgba(148, 163, 184, 0.3);
  border-radius: 8px;
  margin-bottom: 8px;
}
.cpp-style-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
  max-height: 215px;
  overflow-y: auto;
  padding: 2px 4px 4px 2px;
  margin-bottom: 8px;
}
.cpp-style-card {
  border-radius: 8px;
  overflow: hidden;
  border: 2px solid #cbd5e1;
  background: #f1f5f9;
  cursor: pointer;
  transition: transform 0.12s ease, border-color 0.12s ease;
  &:hover {
    transform: translateY(-1px);
    border-color: #60a5fa;
  }
  &.active {
    border-color: #38bdf8;
    box-shadow: 0 0 0 2px rgba(56, 189, 248, 0.35);
  }
}
html.dark .one-click-dialog .cpp-style-card {
  background: rgba(30, 41, 59, 0.9);
  border-color: rgba(148, 163, 184, 0.25);
  &.active {
    border-color: #38bdf8;
  }
}
.cpp-style-img {
  width: 100%;
  height: 78px;
  object-fit: cover;
  display: block;
  background: #0f172a;
}
.cpp-style-meta {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 6px;
  font-size: 11px;
  white-space: nowrap;
  overflow: hidden;
}
.cpp-style-id {
  font-weight: 800;
  color: #38bdf8;
  flex-shrink: 0;
}
.cpp-style-name {
  overflow: hidden;
  text-overflow: ellipsis;
  color: #334155;
}
html.dark .one-click-dialog .cpp-style-name {
  color: #e2e8f0;
}
.auto-plan-box {
  margin-top: 8px;
  border: 1px solid #cbd5e1;
  border-radius: 8px;
  padding: 8px;
  background: #f8fafc;
  max-height: 220px;
  overflow-y: auto;
}
html.dark .one-click-dialog .auto-plan-box {
  background: #0f172a;
  border-color: #334155;
}
.contract-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 8px;
}
.contract-chip {
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 999px;
  background: #e0f2fe;
  color: #0369a1;
}
.contract-chip.scene-chip {
  background: #fef3c7;
  color: #92400e;
}
.contract-chip.prop-chip {
  background: #dcfce7;
  color: #166534;
}
html.dark .one-click-dialog .contract-chip {
  background: #1e293b;
  color: #7dd3fc;
}
.cut-table-wrap {
  overflow-x: auto;
}
.cut-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11px;
  line-height: 1.35;
}
.cut-table th,
.cut-table td {
  text-align: left;
  padding: 5px 6px;
  border-bottom: 1px solid #e2e8f0;
  vertical-align: top;
}
html.dark .one-click-dialog .cut-table th,
html.dark .one-click-dialog .cut-table td {
  border-bottom-color: #334155;
}
.cut-table .nowrap {
  white-space: nowrap;
}
.cut-table .muted {
  color: #64748b;
  font-size: 10px;
}
</style>
