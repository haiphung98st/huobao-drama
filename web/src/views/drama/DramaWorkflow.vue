<template>
  <div class="workflow-container">
    <AppHeader :fixed="false" :show-logo="false">
      <template #left>
        <el-button text @click="goBack" class="back-btn">
          <el-icon><ArrowLeft /></el-icon>
          <span>{{ $t("dramaWorkflow.returnToList") }}</span>
        </el-button>
        <h2 class="drama-title">{{ drama?.title }}</h2>
        <el-tag :type="getStatusType(drama?.status)" size="small">{{
          getStatusText(drama?.status)
        }}</el-tag>
      </template>
      <template #center>
        <!-- 步骤进度条 -->
        <div class="custom-steps">
          <div
            class="step-item"
            :class="{ active: currentStep >= 0, current: currentStep === 0 }"
          >
            <div class="step-circle">1</div>
            <span class="step-text">{{
              $t("dramaWorkflow.episodeScript", {
                number: currentEpisodeNumber,
              })
            }}</span>
          </div>
          <el-icon class="step-arrow"><ArrowRight /></el-icon>
          <div
            class="step-item"
            :class="{ active: currentStep >= 1, current: currentStep === 1 }"
          >
            <div class="step-circle">2</div>
            <span class="step-text">{{
              $t("dramaWorkflow.storyboardBreakdown")
            }}</span>
          </div>
          <el-icon class="step-arrow"><ArrowRight /></el-icon>
          <div
            class="step-item"
            :class="{ active: currentStep >= 2, current: currentStep === 2 }"
          >
            <div class="step-circle">3</div>
            <span class="step-text">{{
              $t("dramaWorkflow.characterImages")
            }}</span>
          </div>
        </div>
      </template>
    </AppHeader>

    <!-- 当前阶段内容区域 -->
    <div class="stage-area">
      <!-- 阶段 0: 剧本生成 -->
      <el-card
        v-show="currentStep === 0"
        shadow="never"
        class="stage-card stage-card-fullscreen"
      >
        <div class="stage-body stage-body-fullscreen">
          <!-- 初始状态：显示创建第一章按钮 -->
          <div
            v-if="!hasScript && !showScriptInput"
            class="create-chapter-prompt"
          >
            <el-empty :description="$t('dramaWorkflow.createChapterPrompt')">
              <el-button
                type="primary"
                size="large"
                @click="startCreateChapter"
                :icon="Document"
              >
                {{
                  $t("dramaWorkflow.createChapter", {
                    number: currentEpisodeNumber,
                  })
                }}
              </el-button>
            </el-empty>
          </div>

          <!-- 未生成剧本时显示表单 -->
          <div v-if="!hasScript && showScriptInput" class="generation-form">
            <div class="script-input-header">
              <el-button
                type="primary"
                :icon="MagicStick"
                @click="generateScriptByAI"
                :loading="generatingScript"
              >
                {{ generatingScript ? $t("dramaWorkflow.generatingScript") : $t("dramaWorkflow.randomGenerate") }}
              </el-button>
            </div>

            <el-input
              v-model="scriptContent"
              type="textarea"
              :placeholder="$t('dramaWorkflow.scriptPlaceholder')"
              class="script-textarea script-textarea-fullscreen"
              :disabled="generatingScript"
            />

            <div class="action-buttons-inline">
              <el-button
                type="primary"
                size="default"
                @click="saveChapterScript"
                :disabled="!scriptContent.trim() || generatingScript"
              >
                <el-icon><Check /></el-icon>
                <span>{{ $t("dramaWorkflow.save") }}</span>
              </el-button>
            </div>
          </div>

          <div v-if="hasScript" class="overview-section">
            <el-divider />

            <div class="episode-info">
              <h3>{{ $t("dramaWorkflow.chapterContent", { number: currentEpisodeNumber }) }}</h3>
              <el-tag type="success" size="large">{{ $t("dramaWorkflow.currentProduction") }}</el-tag>
            </div>
            <div class="overview-content">
              <div class="overview-item script-content-display">
                <el-input
                  v-model="currentEpisode.script_content"
                  type="textarea"
                  :rows="15"
                  readonly
                  class="script-display"
                />
              </div>
            </div>

            <el-divider />

            <div class="action-buttons">
              <el-button type="success" size="large" @click="nextStep">
                {{ $t("dramaWorkflow.startSplitShot") }}
                <el-icon><ArrowRight /></el-icon>
              </el-button>
            </div>
          </div>
        </div>
      </el-card>

      <!-- 阶段 1: 分镜拆解 -->
      <el-card v-show="currentStep === 1" shadow="never" class="stage-card">
        <template #header>
          <div class="stage-header">
            <div class="header-left">
              <el-icon :size="48" color="#409eff"><Film /></el-icon>
              <div class="header-info">
                <h2>{{ $t("dramaWorkflow.splitShot") }}</h2>
                <p>{{ $t("dramaWorkflow.splitShotDesc", { number: currentEpisodeNumber }) }}</p>
              </div>
            </div>
            <el-tag
              v-if="currentEpisode?.shots?.length"
              type="success"
              size="large"
            >
              {{ $t("dramaWorkflow.shotCount", { count: currentEpisode.shots.length }) }}
            </el-tag>
          </div>
        </template>

        <div class="stage-body">
          <!-- 分镜列表 -->
          <div
            v-if="currentEpisode?.shots && currentEpisode.shots.length > 0"
            class="shots-list"
          >
            <div class="shots-header">
              <h3>{{ $t("dramaWorkflow.shotList") }}</h3>
              <el-button
                type="primary"
                @click="parseShotsToCharacters"
                :loading="parsingCharacters"
                :icon="User"
              >
                {{ $t("dramaWorkflow.parseCharacters") }}
              </el-button>
            </div>

            <el-table
              :data="currentEpisode.shots"
              border
              stripe
              style="margin-top: 16px"
            >
              <el-table-column type="index" :label="$t('dramaWorkflow.shotNumber')" width="80" />
              <el-table-column
                prop="content"
                :label="$t('dramaWorkflow.shotContent')"
                show-overflow-tooltip
              />
              <el-table-column :label="$t('dramaWorkflow.duration')" width="100">
                <template #default="{ row }">
                  {{ row.duration || "-" }}{{ $t("professionalEditor.seconds") }}
                </template>
              </el-table-column>
              <el-table-column :label="$t('dramaWorkflow.operations')" width="100" fixed="right">
                <template #default="{ row, $index }">
                  <el-button
                    type="primary"
                    size="small"
                    @click="editShot(row, $index)"
                  >
                    {{ $t("dramaWorkflow.divide") }}
                  </el-button>
                </template>
              </el-table-column>
            </el-table>

            <div class="action-buttons" style="margin-top: 24px">
              <el-button @click="regenerateShots" :icon="MagicStick">
                {{ $t("dramaWorkflow.reGenerateShots") }}
              </el-button>
              <el-button
                type="success"
                @click="nextStep"
                :disabled="!hasCharacters"
              >
                {{ $t("dramaWorkflow.nextStepCharacterImages") }}
                <el-icon><ArrowRight /></el-icon>
              </el-button>
            </div>
          </div>

          <!-- 未拆分时显示 -->
          <div v-else class="empty-shots">
            <el-empty :description="$t('dramaWorkflow.splitStoryboardFirst')">
              <el-button
                type="primary"
                @click="generateShots"
                :loading="generatingShots"
                :icon="MagicStick"
              >
                {{
                  generatingShots
                    ? $t("dramaWorkflow.aiSplitting")
                    : $t("dramaWorkflow.aiAutoSplit")
                }}
              </el-button>
            </el-empty>
          </div>
        </div>
      </el-card>

      <!-- 阶段 2: 角色图片 -->
      <el-card
        v-show="currentStep === 2"
        shadow="never"
        class="stage-card stage-card-fullscreen"
      >
        <div class="stage-body stage-body-fullscreen">
          <div class="batch-toolbar-compact">
            <div class="toolbar-left">
              <el-checkbox
                v-model="selectAllCharacters"
                @change="handleSelectAllCharacters"
                :indeterminate="isCharacterIndeterminate"
              >
                {{ $t("common.selectAll") }}
              </el-checkbox>
              <span class="selection-info"
                >{{ $t("dramaWorkflow.selected") }}
                {{ selectedCharacterIds.length }}/{{
                  drama?.characters?.length || 0
                }}</span
              >
            </div>
            <div class="toolbar-right">
              <span class="stats-compact"
                >{{ $t("dramaWorkflow.characterCount") }}:
                {{ drama?.characters?.length || 0 }} |
                {{ $t("dramaWorkflow.generated") }}:
                {{ characterImagesCount || 0 }}</span
              >
              <el-button
                type="primary"
                size="small"
                :disabled="selectedCharacterIds.length === 0"
                :loading="batchGenerating"
                @click="batchGenerateCharacterImages"
                :icon="MagicStick"
              >
                {{ $t("dramaWorkflow.batchGenerate") }}({{
                  selectedCharacterIds.length
                }})
              </el-button>
              <el-button
                type="success"
                size="small"
                @click="nextStep"
                :disabled="!allCharactersHaveImages"
              >
                {{ $t("dramaWorkflow.nextStep") }}
                <el-icon><ArrowRight /></el-icon>
              </el-button>
            </div>
          </div>

          <div class="character-cards-area-fullscreen">
            <el-row :gutter="16">
              <el-col
                :span="4"
                v-for="character in drama?.characters"
                :key="character.id"
              >
                <el-card
                  shadow="hover"
                  class="character-card"
                  :class="{
                    'has-image': character.image_url,
                    selected: isCharacterSelected(character.id),
                  }"
                >
                  <el-checkbox
                    class="card-checkbox"
                    :model-value="isCharacterSelected(character.id)"
                    @change="toggleCharacterSelection(character.id)"
                  />
                  <div class="character-preview">
                    <img
                      v-if="hasImage(character)"
                      :src="getImageUrl(character)"
                      :alt="character.name"
                    />
                    <el-avatar v-else :size="120">{{
                      character.name[0]
                    }}</el-avatar>
                  </div>

                  <div class="character-info">
                    <h4>{{ character.name }}</h4>
                    <el-tag
                      :type="character.role === 'main' ? 'danger' : 'info'"
                      size="small"
                    >
                      {{
                        character.role === "main"
                          ? $t("dramaWorkflow.main")
                          : character.role === "supporting"
                            ? $t("dramaWorkflow.supporting")
                            : $t("dramaWorkflow.minor")
                      }}
                    </el-tag>
                    <p class="desc">
                      {{ character.appearance || character.description }}
                    </p>
                    <el-button
                      size="small"
                      text
                      type="primary"
                      @click="editCharacterDescription(character)"
                      :icon="Edit"
                    >
                      {{ $t("dramaWorkflow.editDesc") }}
                    </el-button>
                  </div>

                  <div
                    v-if="character.image_generation_status === 'failed'"
                    class="error-hint"
                    style="margin-bottom: 10px"
                  >
                    <el-alert type="error" :closable="false" show-icon>
                      <template #title> Tạo thất bại </template>
                      <template
                        #default
                        v-if="character.image_generation_error"
                      >
                        {{ character.image_generation_error }}
                      </template>
                    </el-alert>
                  </div>

                  <div class="character-actions">
                    <el-button
                      type="primary"
                      size="small"
                      :loading="generatingCharacterIds.includes(character.id)"
                      @click="generateCharacterImage(character)"
                      :icon="MagicStick"
                    >
                      <span v-if="generatingCharacterIds.includes(character.id)"
                        >{{ $t("dramaWorkflow.generating") }}</span
                      >
                      <span
                        v-else-if="
                          character.image_generation_status === 'failed'
                        "
                        >{{ $t("dramaWorkflow.regenerate") }}</span
                      >
                      <span v-else>{{ $t("dramaWorkflow.aiGenCharacter") }}</span>
                    </el-button>
                    <el-button
                      size="small"
                      @click="openUploadDialog(character)"
                      :icon="UploadFilled"
                    >
                      {{ $t("dramaWorkflow.uploadImage") }}
                    </el-button>
                    <el-button
                      size="small"
                      @click="openCharacterLibrary(character)"
                      :icon="FolderOpened"
                    >
                      {{ $t("dramaWorkflow.selectFromLibrary") }}
                    </el-button>
                    <el-button
                      v-if="hasImage(character)"
                      size="small"
                      type="success"
                      plain
                      @click="addToCharacterLibrary(character)"
                      :icon="Plus"
                    >
                      {{ $t("dramaWorkflow.addToLibrary") }}
                    </el-button>
                    <el-button
                      size="small"
                      type="danger"
                      plain
                      @click="deleteCharacter(character)"
                      :icon="Delete"
                    >
                      {{ $t("dramaWorkflow.deleteCharacter") }}
                    </el-button>
                  </div>
                </el-card>
              </el-col>

              <!-- 添加角色卡片 -->
              <el-col :span="4">
                <el-card
                  shadow="hover"
                  class="character-card add-character-card"
                  @click="openAddCharacterDialog"
                >
                  <div class="add-character-content">
                    <el-icon :size="40" color="#909399"><Plus /></el-icon>
                    <span class="add-text">{{ $t("dramaWorkflow.addCharacter") }}</span>
                  </div>
                </el-card>
              </el-col>
            </el-row>
          </div>
        </div>
      </el-card>

      <!-- 阶段 3: 剧集制作 -->
      <el-card v-show="currentStep === 3" shadow="never" class="stage-card">
        <template #header>
          <div class="stage-header">
            <div class="header-left">
              <el-icon :size="48" color="#409eff"><Film /></el-icon>
              <div class="header-info">
                <h2>{{ $t("dramaWorkflow.episodeProduction") }}</h2>
                <p>{{ $t("dramaWorkflow.episodeProductionDesc") }}</p>
              </div>
            </div>
            <el-tag
              v-if="completedEpisodesCount > 0"
              type="success"
              size="large"
            >
              {{ completedEpisodesCount }}/{{
                drama?.episodes?.length || 0
              }}
              {{ $t("dramaWorkflow.completed") }}
            </el-tag>
          </div>
        </template>

        <div class="stage-body">
          <div class="stats-row">
            <div class="stat-box">
              <div class="stat-label">{{ $t("dramaWorkflow.totalEpisodes") }}</div>
              <div class="stat-value">{{ drama?.episodes?.length || 0 }}</div>
            </div>
            <div class="stat-box">
              <div class="stat-label">{{ $t("dramaWorkflow.completed") }}</div>
              <div class="stat-value">{{ completedEpisodesCount || 0 }}</div>
            </div>
            <div class="stat-box">
              <div class="stat-label">{{ $t("dramaWorkflow.totalProgress") }}</div>
              <div class="stat-value">{{ overallProgress }}%</div>
            </div>
          </div>

          <el-divider />

          <h3>{{ $t("dramaWorkflow.episodeList") }}</h3>
          <el-table
            :data="sortedEpisodes"
            border
            size="small"
            max-height="400"
            style="margin-bottom: 24px"
          >
            <el-table-column
              prop="episode_number"
              :label="$t('dramaWorkflow.number')"
              width="80"
              sortable
            />
            <el-table-column prop="title" :label="$t('dramaWorkflow.title')" width="200" />
            <el-table-column
              prop="description"
              :label="$t('dramaWorkflow.summary')"
              show-overflow-tooltip
            />
            <el-table-column :label="$t('dramaWorkflow.status')" width="100">
              <template #default="{ row }">
                <el-tag
                  :type="row.status === 'completed' ? 'success' : 'info'"
                  size="small"
                >
                  {{ row.status === "completed" ? $t("dramaWorkflow.completed") : $t("dramaWorkflow.inProgress") }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="Duration" width="100">
              <template #default="{ row }">
                {{ row.duration ? `${row.duration}${$t("professionalEditor.seconds")}` : "-" }}
              </template>
            </el-table-column>
            <el-table-column :label="$t('dramaWorkflow.actions')" width="120" fixed="right">
              <template #default="{ row }">
                <el-button
                  type="primary"
                  size="small"
                  @click="goToEpisodeDetail(row.id)"
                >
                  {{ $t("dramaWorkflow.enterProduction") }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="action-area">
            <h3>{{ $t("dramaWorkflow.actions") }}</h3>
            <p class="hint-text">
              {{ $t("dramaWorkflow.clickToEnterProduction") }}
            </p>
            <el-button
              type="primary"
              size="large"
              @click="goToEpisodeList"
              class="main-action-btn"
            >
              <el-icon :size="20"><Film /></el-icon>
              <span>{{ $t("dramaWorkflow.enterProduction") }}</span>
            </el-button>
          </div>
        </div>
      </el-card>
    </div>

    <!-- 编辑角色描述对话框 -->
    <el-dialog
      v-model="editDescDialogVisible"
      :title="$t('dramaWorkflow.editCharacterDesc')"
      width="600px"
    >
      <el-form v-if="editingCharacter" label-width="100px">
        <el-form-item :label="$t('dramaWorkflow.characterName')">
          <el-input v-model="editingCharacter.name" disabled />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.appearanceDesc')">
          <el-input
            v-model="editingCharacter.appearance"
            type="textarea"
            :rows="4"
            :placeholder="$t('dramaWorkflow.appearancePlaceholder')"
            maxlength="500"
            show-word-limit
          />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.personalityDesc')">
          <el-input
            v-model="editingCharacter.personality"
            type="textarea"
            :rows="3"
            :placeholder="$t('dramaWorkflow.personalityPlaceholder')"
            maxlength="300"
            show-word-limit
          />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.characterSummary')">
          <el-input
            v-model="editingCharacter.description"
            type="textarea"
            :rows="3"
            :placeholder="$t('dramaWorkflow.characterSummaryPlaceholder')"
            maxlength="500"
            show-word-limit
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDescDialogVisible = false">{{ $t("dramaWorkflow.cancel") }}</el-button>
        <el-button
          type="primary"
          @click="saveCharacterDescription"
          :loading="saving"
          >{{ $t("dramaWorkflow.save") }}</el-button
        >
      </template>
    </el-dialog>

    <!-- 添加角色对话框 -->
    <el-dialog
      v-model="addCharacterDialogVisible"
      :title="$t('dramaWorkflow.addNewCharacter')"
      width="600px"
    >
      <el-form :model="newCharacter" label-width="80px">
        <el-form-item :label="$t('dramaWorkflow.characterName')" required>
          <el-input v-model="newCharacter.name" placeholder="Vui lòng nhập tên nhân vật" />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.selectCharacterType')">
          <el-select v-model="newCharacter.role" :placeholder="$t('dramaWorkflow.selectCharacterType')">
            <el-option :label="$t('dramaWorkflow.main')" value="main" />
            <el-option :label="$t('dramaWorkflow.supporting')" value="supporting" />
            <el-option :label="$t('dramaWorkflow.minor')" value="minor" />
          </el-select>
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.appearanceDesc')">
          <el-input
            v-model="newCharacter.appearance"
            type="textarea"
            :rows="3"
            :placeholder="$t('dramaWorkflow.appearancePlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.personalityDesc')">
          <el-input
            v-model="newCharacter.personality"
            type="textarea"
            :rows="3"
            :placeholder="$t('dramaWorkflow.personalityPlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="$t('dramaWorkflow.characterSummary')" required>
          <el-input
            v-model="newCharacter.description"
            type="textarea"
            :rows="4"
            :placeholder="$t('dramaWorkflow.characterDescPlaceholder')"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addCharacterDialogVisible = false">{{ $t("dramaWorkflow.cancel") }}</el-button>
        <el-button type="primary" @click="addCharacter" :loading="saving"
          >{{ $t("dramaWorkflow.add") }}</el-button
        >
      </template>
    </el-dialog>

    <!-- 角色库选择对话框 -->
    <el-dialog
      v-model="libraryDialogVisible"
      :title="$t('dramaWorkflow.selectFromLibrary')"
      width="800px"
    >
      <div class="library-grid" v-if="characterLibrary.length > 0">
        <el-row :gutter="16">
          <el-col :span="6" v-for="item in characterLibrary" :key="item.id">
            <el-card
              shadow="hover"
              class="library-item"
              @click="selectFromLibrary(item)"
              :body-style="{ padding: '10px' }"
            >
              <img
                :src="getImageUrl(item)"
                :alt="item.name"
                class="library-image"
              />
              <div class="library-info">
                <div class="library-name">{{ item.name }}</div>
                <el-tag size="small">{{ item.category || $t("dramaWorkflow.unclassified") }}</el-tag>
              </div>
            </el-card>
          </el-col>
        </el-row>
      </div>
      <el-empty v-else :description="$t('dramaWorkflow.emptyLibraryPrompt')" />
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import {
  MagicStick,
  Film,
  User,
  Picture,
  ArrowLeft,
  ArrowRight,
  Edit,
  Document,
  ArrowDown,
  Upload,
  UploadFilled,
  FolderOpened,
  Plus,
  WarningFilled,
  InfoFilled,
  Check,
  Delete,
} from "@element-plus/icons-vue";
import { dramaAPI } from "@/api/drama";
import { generationAPI } from "@/api/generation";
import { characterLibraryAPI } from "@/api/character-library";
import request from "@/utils/request";
import type { Drama, DramaStatus } from "@/types/drama";
import { AppHeader } from "@/components/common";
import { getImageUrl, hasImage } from "@/utils/image";

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const drama = ref<Drama>();
const currentStep = ref(0);
const currentEpisodeNumber = ref(1); // 当前正在创作的集数
const generatingCharacterIds = ref<(number | string)[]>([]);
const batchGenerating = ref(false);
const selectedCharacterIds = ref<(number | string)[]>([]);
const selectAllCharacters = ref(false);
const generatingScript = ref(false);
const scriptContent = ref("");
const showScriptInput = ref(false); // 控制是否显示剧本输入框

// 分镜相关状态
const generatingShots = ref(false);
const parsingCharacters = ref(false);

const isCharacterIndeterminate = computed(() => {
  const selectedCount = selectedCharacterIds.value.length;
  const totalCount = drama.value?.characters?.length || 0;
  return selectedCount > 0 && selectedCount < totalCount;
});

const isCharacterSelected = (id: number | string) => {
  return selectedCharacterIds.value.includes(id);
};

const toggleCharacterSelection = (id: number | string) => {
  const index = selectedCharacterIds.value.indexOf(id);
  if (index > -1) {
    selectedCharacterIds.value.splice(index, 1);
  } else {
    selectedCharacterIds.value.push(id);
  }
  updateSelectAllCharactersState();
};

const handleSelectAllCharacters = (val: boolean) => {
  if (val && drama.value?.characters) {
    selectedCharacterIds.value = drama.value.characters.map((c) => c.id);
  } else {
    selectedCharacterIds.value = [];
  }
};

const updateSelectAllCharactersState = () => {
  const totalCount = drama.value?.characters?.length || 0;
  selectAllCharacters.value =
    selectedCharacterIds.value.length === totalCount && totalCount > 0;
};
const libraryDialogVisible = ref(false);
const selectedCharacter = ref<any>(null);
const characterLibrary = ref<any[]>([]);
const editDescDialogVisible = ref(false);
const editingCharacter = ref<any>(null);
const saving = ref(false);
const addCharacterDialogVisible = ref(false);
const newCharacter = ref({
  name: "",
  role: "supporting",
  appearance: "",
  personality: "",
  description: "",
});

// 各阶段完成状态
// 判断当前集是否已有剧本
const hasScript = computed(() => {
  if (!drama.value?.episodes || drama.value.episodes.length === 0) {
    return false;
  }
  // 检查当前集是否存在
  const currentEpisode = drama.value.episodes.find(
    (ep) => ep.episode_number === currentEpisodeNumber.value,
  );
  return (
    currentEpisode &&
    currentEpisode.script_content &&
    currentEpisode.script_content.length > 0
  );
});

// 获取当前集
const currentEpisode = computed(() => {
  if (!drama.value?.episodes) return null;
  return drama.value.episodes.find(
    (ep) => ep.episode_number === currentEpisodeNumber.value,
  );
});

// 判断是否有角色
const hasCharacters = computed(() => {
  return drama.value?.characters && drama.value.characters.length > 0;
});
const episodesCount = computed(() => drama.value?.episodes?.length || 0);
const sortedEpisodes = computed(() => {
  if (!drama.value?.episodes) return [];
  return [...drama.value.episodes].sort(
    (a, b) => a.episode_number - b.episode_number,
  );
});
const charactersCount = computed(() => drama.value?.characters?.length || 0);
const characterImagesCount = computed(() => {
  return drama.value?.characters?.filter((c) => c.image_url).length || 0;
});
const allCharactersHaveImages = computed(() => {
  if (!drama.value?.characters || drama.value.characters.length === 0) {
    return false;
  }
  return drama.value.characters.every(
    (c) => c.image_url && c.image_url.length > 0,
  );
});
const completedEpisodesCount = computed(() => {
  return 0;
});
const overallProgress = computed(() => {
  return 0;
});

// 修复图片URL协议问题
const fixImageUrl = (url: string | undefined | null): string => {
  if (!url) return "";
  // 如果是blob URL，直接返回
  if (url.startsWith("blob:")) return url;
  return url;
};

// 状态标签
const getStatusType = (status?: DramaStatus) => {
  const types: Partial<Record<DramaStatus, string>> = {
    draft: "info",
    planning: "primary",
    production: "warning",
    generating: "warning",
    completed: "success",
    archived: "info",
    error: "danger",
  };
  return status ? types[status] : "info";
};

const getStatusText = (status?: DramaStatus) => {
  const texts: Partial<Record<DramaStatus, string>> = {
    draft: "Draft",
    planning: "Planning",
    production: "In Production",
    generating: "Generating",
    completed: "Completed",
    archived: "Archived",
    error: "Error",
  };
  return status ? texts[status] : "Unknown";
};

// 导航
const goBack = () => {
  router.push("/dramas");
};

const prevStep = () => {
  if (currentStep.value > 0) {
    currentStep.value--;
    updateUrlState();
  }
};

const nextStep = () => {
  if (currentStep.value < 2) {
    currentStep.value++;
    updateUrlState();
  }
};

// 更新URL状态，保存当前步骤
const updateUrlState = () => {
  router.replace({
    query: {
      ...route.query,
      step: currentStep.value.toString(),
    },
  });
};

// 页面跳转
const goToScriptGeneration = () => {
  router.push(`/dramas/${drama.value?.id}/script`);
};

// AI流式生成剧本
const generateScriptByAI = async () => {
  if (!drama.value?.title) {
    ElMessage.warning("Project title is missing");
    return;
  }

  generatingScript.value = true;
  scriptContent.value = "";

  try {
    const response = await fetch("/api/v1/ai/generate-script-stream", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        drama_title: drama.value.title,
        drama_id: drama.value.id,
      }),
    });

    if (!response.ok) {
      throw new Error("Tạo thất bại");
    }

    const reader = response.body?.getReader();
    const decoder = new TextDecoder();

    if (!reader) {
      throw new Error("Failed to read response stream");
    }

    while (true) {
      const { done, value } = await reader.read();
      if (done) break;

      const chunk = decoder.decode(value, { stream: true });
      scriptContent.value += chunk;
    }

    ElMessage.success("Script generation completed");
  } catch (error: any) {
    ElMessage.error(error.message || "Tạo thất bại");
    scriptContent.value = "";
  } finally {
    generatingScript.value = false;
  }
};

// 保存章节剧本（不解析角色）
const saveChapterScript = async () => {
  if (!scriptContent.value.trim()) {
    ElMessage.warning("Please enter episode content");
    return;
  }

  generatingScript.value = true;
  try {
    ElMessage.info("Saving episode...");

    // 保存当前章节内容，不进行角色解析
    const existingEpisodes = drama.value?.episodes || [];
    const episodeIndex = existingEpisodes.findIndex(
      (ep) => ep.episode_number === currentEpisodeNumber.value,
    );

    const currentEpisodeData = {
      episode_number: currentEpisodeNumber.value,
      title: `Episode ${currentEpisodeNumber.value}`,
      script_content: scriptContent.value,
      description: "",
      duration: 0,
      status: "draft",
    };

    let episodesToSave;
    if (episodeIndex > -1) {
      // 更新现有章节
      episodesToSave = [...existingEpisodes];
      episodesToSave[episodeIndex] = {
        ...existingEpisodes[episodeIndex],
        ...currentEpisodeData,
      };
    } else {
      // 添加新章节
      episodesToSave = [
        ...existingEpisodes.map((ep) => ({
          episode_number: ep.episode_number,
          title: ep.title,
          script_content: ep.script_content,
          description: ep.description,
          duration: ep.duration,
          status: ep.status,
        })),
        currentEpisodeData,
      ];
    }

    await dramaAPI.saveEpisodes(drama.value!.id, episodesToSave);

    ElMessage.success(`Episode ${currentEpisodeNumber.value} saved`);
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.message || "Save failed");
  } finally {
    generatingScript.value = false;
  }
};

// 编辑角色描述
const editCharacterDescription = (character: any) => {
  editingCharacter.value = { ...character };
  editDescDialogVisible.value = true;
};

// 保存角色描述
const saveCharacterDescription = async () => {
  if (!editingCharacter.value) return;

  saving.value = true;
  try {
    await characterLibraryAPI.updateCharacter(editingCharacter.value.id, {
      appearance: editingCharacter.value.appearance,
      personality: editingCharacter.value.personality,
      description: editingCharacter.value.description,
    });

    ElMessage.success("Character description updated");
    editDescDialogVisible.value = false;
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || "Save failed");
  } finally {
    saving.value = false;
  }
};

// 集数切换
const switchEpisode = (episodeNumber: number) => {
  currentEpisodeNumber.value = episodeNumber;
  // 加载该集的剧本内容
  const episode = drama.value?.episodes?.find(
    (ep) => ep.episode_number === episodeNumber,
  );
  if (episode && episode.script_content) {
    scriptContent.value = episode.script_content;
  } else {
    scriptContent.value = "";
  }
};

// 开始创建章节
const startCreateChapter = () => {
  showScriptInput.value = true;
};

// 创建下一集
const createNextEpisode = () => {
  currentEpisodeNumber.value = episodesCount.value + 1;
  scriptContent.value = "";
  showScriptInput.value = true; // 显示输入框
  currentStep.value = 0;
};

// 编辑当前集剧本
const editCurrentEpisodeScript = () => {
  if (currentEpisode.value?.script_content) {
    scriptContent.value = currentEpisode.value.script_content;
  }
};

// AI自动拆分分镜
const generateShots = async () => {
  if (!currentEpisode.value?.script_content) {
    ElMessage.warning(t("dramaWorkflow.pleaseWriteScript"));
    return;
  }

  generatingShots.value = true;
  try {
    ElMessage.info("AI is splitting shots...");

    // 调用分镜拆分API
    const result = await generationAPI.generateShots({
      episode_id: currentEpisode.value.id,
      script_content: currentEpisode.value.script_content,
    });

    ElMessage.success(`Split into ${result.shots.length} shots`);
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || "Split failed");
  } finally {
    generatingShots.value = false;
  }
};

// 重新拆分分镜
const regenerateShots = async () => {
  await ElMessageBox.confirm(
    t("dramaWorkflow.reGenerateShotsConfirm"),
    t("dramaWorkflow.reGenerateShots"),
    {
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel"),
      type: "warning",
    },
  );
  await generateShots();
};

// 编辑镜头
const editShot = (shot: any, index: number) => {
  // TODO: 打开镜头编辑对话框
  ElMessage.info("Chức năng chỉnh sửa cảnh đang phát triển");
};

// 从分镜解析角色
const parseShotsToCharacters = async () => {
  if (!currentEpisode.value?.shots || currentEpisode.value.shots.length === 0) {
    ElMessage.warning("Vui lòng thực hiện phân cảnh trước");
    return;
  }

  parsingCharacters.value = true;
  try {
    ElMessage.info("Đang trích xuất nhân vật...");

    // 从所有镜头内容中提取角色
    const shotsContent = currentEpisode.value.shots
      .map((s: any) => s.content)
      .join("\n");

    const parseResult = await generationAPI.parseScript({
      drama_id: drama.value!.id,
      script_content: shotsContent,
      auto_split: false,
    });

    if (parseResult.characters && parseResult.characters.length > 0) {
      const existingCharacters = drama.value?.characters || [];
      const existingNames = new Set(existingCharacters.map((c) => c.name));

      // 只添加新角色
      const newCharacters = parseResult.characters.filter(
        (c: any) => !existingNames.has(c.name),
      );

      if (newCharacters.length > 0) {
        const allCharacters = [
          ...existingCharacters.map((c) => ({
            name: c.name,
            role: c.role,
            appearance: c.appearance,
            personality: c.personality,
            description: c.description,
          })),
          ...newCharacters,
        ];
        await dramaAPI.saveCharacters(drama.value!.id, allCharacters);
        ElMessage.success(`Trích xuất thành công ${newCharacters.length} nhân vật mới`);
      } else {
        ElMessage.info("Không tìm thấy nhân vật mới");
      }
    } else {
      ElMessage.warning("Không trích xuất được thông tin nhân vật");
    }

    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || "Trích xuất thất bại");
  } finally {
    parsingCharacters.value = false;
  }
};

// 打开添加角色对话框
const openAddCharacterDialog = () => {
  newCharacter.value = {
    name: "",
    role: "supporting",
    appearance: "",
    personality: "",
    description: "",
  };
  addCharacterDialogVisible.value = true;
};

// 添加角色
const addCharacter = async () => {
  if (!newCharacter.value.name.trim()) {
    ElMessage.warning("Vui lòng nhập tên nhân vật");
    return;
  }

  if (!newCharacter.value.description.trim()) {
    ElMessage.warning("Vui lòng nhập mô tả nhân vật");
    return;
  }

  saving.value = true;
  try {
    // 将新角色添加到现有角色列表中，而不是覆盖
    const existingCharacters = drama.value?.characters || [];
    const allCharacters = [
      ...existingCharacters.map((c) => ({
        name: c.name,
        role: c.role,
        appearance: c.appearance,
        personality: c.personality,
        description: c.description,
      })),
      {
        name: newCharacter.value.name,
        role: newCharacter.value.role,
        appearance: newCharacter.value.appearance,
        personality: newCharacter.value.personality,
        description: newCharacter.value.description,
      },
    ];

    await dramaAPI.saveCharacters(drama.value!.id, allCharacters);

    ElMessage.success("Thêm nhân vật thành công");
    addCharacterDialogVisible.value = false;
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || "Thêm thất bại");
  } finally {
    saving.value = false;
  }
};

// 删除角色
const deleteCharacter = async (character: any) => {
  try {
    // 检查角色是否在角色库中
    if (character.library_id) {
      ElMessage.warning("Nhân vật này từ Thư viện, vui lòng xóa tại Thư viện");
      return;
    }

    await ElMessageBox.confirm(
      `Bạn có chắc muốn xóa nhân vật "${character.name}"? Thao tác không thể hoàn tác.`,
      "Xóa Nhân vật",
      {
        confirmButtonText: "Xác nhận",
        cancelButtonText: "Hủy",
        type: "warning",
      },
    );

    saving.value = true;
    // 从现有角色列表中移除该角色，然后保存
    const remainingCharacters = drama
      .value!.characters!.filter((c) => c.id !== character.id)
      .map((c) => ({
        name: c.name,
        role: c.role,
        appearance: c.appearance,
        personality: c.personality,
        description: c.description,
      }));

    await dramaAPI.saveCharacters(drama.value!.id, remainingCharacters);

    ElMessage.success("Đã xóa nhân vật");
    await loadDramaData();
  } catch (error: any) {
    if (error !== "cancel") {
      ElMessage.error(error.response?.data?.message || "Xóa thất bại");
    }
  } finally {
    saving.value = false;
  }
};

const generateCharacterImage = async (character: any) => {
  if (generatingCharacterIds.value.includes(character.id)) return;

  generatingCharacterIds.value.push(character.id);
  try {
    const res = await characterLibraryAPI.generateCharacterImage(character.id);
    ElMessage.success(`${character.name} đã tạo ảnh thành công`);
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(
      error.response?.data?.message || `${character.name}Tạo thất bại`,
    );
  } finally {
    const index = generatingCharacterIds.value.indexOf(character.id);
    if (index > -1) {
      generatingCharacterIds.value.splice(index, 1);
    }
  }
};

const batchGenerateCharacterImages = async () => {
  if (selectedCharacterIds.value.length === 0) {
    ElMessage.warning("Vui lòng chọn nhân vật để tạo");
    return;
  }

  if (selectedCharacterIds.value.length > 10) {
    ElMessage.warning("Tối đa 10 nhân vật mỗi lần");
    return;
  }

  batchGenerating.value = true;
  generatingCharacterIds.value = [...selectedCharacterIds.value];

  try {
    await characterLibraryAPI.batchGenerateCharacterImages(
      selectedCharacterIds.value.map((id) => String(id)),
    );

    ElMessage.success(
      `Batch task submitted for ${selectedCharacterIds.value.length} character(s)`,
    );

    // 轮询检查生成状态
    startCharacterPolling();
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || "Batch generation failed");
    batchGenerating.value = false;
    generatingCharacterIds.value = [];
  }
};

let characterPollingTimer: number | null = null;

const startCharacterPolling = () => {
  if (characterPollingTimer) return;

  characterPollingTimer = window.setInterval(async () => {
    try {
      await loadDramaData();

      if (!drama.value?.characters) return;

      // 检查每个选中角色的状态
      let completedCount = 0;
      let failedCount = 0;
      const failedCharacters: string[] = [];

      selectedCharacterIds.value.forEach((id) => {
        const char = drama.value?.characters?.find((c) => c.id === id);
        if (char) {
          if (char.image_url) {
            completedCount++;
          } else if (char.image_generation_status === "failed") {
            failedCount++;
            failedCharacters.push(char.name);
          }
        }
      });

      // 如果所有任务都完成（成功或失败），停止轮询
      if (completedCount + failedCount === selectedCharacterIds.value.length) {
        stopCharacterPolling();

        if (failedCount > 0) {
          ElMessage.warning(
            `Kết quả hàng loạt: ${completedCount} thành công, ${failedCount} thất bại (${failedCharacters.join("、")}）`,
          );
        } else {
          ElMessage.success("Hoàn tất tạo hàng loạt");
        }
      }
    } catch (error) {
      console.error("Lỗi kiểm tra trạng thái:", error);
    }
  }, 5000); // 每5秒检查一次
};

const stopCharacterPolling = () => {
  if (characterPollingTimer) {
    clearInterval(characterPollingTimer);
    characterPollingTimer = null;
  }
  batchGenerating.value = false;
  generatingCharacterIds.value = [];
  selectedCharacterIds.value = [];
  selectAllCharacters.value = false;
};

const openUploadDialog = (character: any) => {
  selectedCharacter.value = character;

  // 创建临时文件输入框
  const input = document.createElement("input");
  input.type = "file";
  input.accept = "image/jpeg,image/png,image/jpg";

  input.onchange = async (e: any) => {
    const file = e.target.files?.[0];
    if (!file) return;

    // 验证文件大小（10MB）
    if (file.size > 10 * 1024 * 1024) {
      ElMessage.error("Ảnh không được vượt quá 10MB");
      return;
    }

    try {
      // 创建FormData上传文件
      const formData = new FormData();
      formData.append("file", file);

      ElMessage.info("Đang tải ảnh lên...");

      // 上传到后端MinIO（后端会自动更新数据库）
      await request.post<{ url: string }>(
        `/characters/${selectedCharacter.value.id}/upload-image`,
        formData,
        {
          headers: {
            "Content-Type": "multipart/form-data",
          },
        },
      );

      ElMessage.success("Upload ảnh thành công");
      await loadDramaData();
    } catch (error: any) {
      ElMessage.error(error.message || "Upload thất bại");
    }
  };

  // 触发文件选择
  input.click();
};

const openCharacterLibrary = async (character: any) => {
  selectedCharacter.value = character;
  try {
    const res = await characterLibraryAPI.list({ page: 1, page_size: 100 });
    characterLibrary.value = res.items || [];
  } catch (error: any) {
    ElMessage.error(error.message || "Failed to load character library");
    characterLibrary.value = [];
  }
  libraryDialogVisible.value = true;
};

const selectFromLibrary = async (libraryItem: any) => {
  try {
    await characterLibraryAPI.applyFromLibrary(
      selectedCharacter.value.id,
      libraryItem.id,
    );
    ElMessage.success("Đã áp dụng ảnh từ Thư viện");
    libraryDialogVisible.value = false;
    await loadDramaData();
  } catch (error: any) {
    ElMessage.error(error.message || "Áp dụng thất bại");
  }
};

const addToCharacterLibrary = async (character: any) => {
  try {
    await characterLibraryAPI.addCharacterToLibrary(character.id);
    ElMessage.success(`${character.name} đã được thêm vào Thư viện`);
  } catch (error: any) {
    ElMessage.error(error.message || "Thêm vào thư viện thất bại");
  }
};

const goToEpisodeList = () => {
  router.push(`/dramas/${drama.value?.id}/episodes`);
};

const goToEpisodeDetail = (episodeId: string) => {
  router.push(`/dramas/${drama.value?.id}/episodes/${episodeId}`);
};

const loadDramaData = async () => {
  const dramaId = route.params.id as string;
  try {
    drama.value = await dramaAPI.get(dramaId);
  } catch (error: any) {
    ElMessage.error(error.message || "Không thể tải thông tin kịch bản");
    router.push("/dramas");
  }
};

onMounted(() => {
  loadDramaData();
});
</script>

<style scoped>
.workflow-container {
  min-height: 100vh;
  background: #f8fafc;
  transition: background var(--transition-normal);
}

.dark .workflow-container {
  background: #0f172a;
}

.workflow-header {
  background: var(--bg-card);
  border-bottom: 1px solid var(--border-primary);
  padding: 10px 24px;
  margin-bottom: 0;
}

.header-single-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 32px;
}

.header-left-section {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}

.back-btn {
  color: var(--text-secondary);
  padding: 0;
  margin-right: 4px;
}

.back-btn:hover {
  color: #0ea5e9;
}

.drama-title {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  white-space: nowrap;
}

.steps-inline {
  flex: 1;
  display: flex;
  justify-content: center;
  min-width: 0;
}

.custom-steps {
  display: flex;
  align-items: center;
  gap: 16px;
}

.step-item {
  display: flex;
  align-items: center;
  gap: 8px;
}

.step-circle {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  background: #e4e7ed;
  color: #909399;
  transition: all 0.3s;
}

.step-item.active .step-circle {
  background: #409eff;
  color: #ffffff;
}

.step-item.current .step-circle {
  background: #409eff;
  color: #ffffff;
  box-shadow: 0 0 0 3px rgba(64, 158, 255, 0.2);
}

.step-text {
  font-size: 13px;
  font-weight: 500;
  color: #909399;
  transition: color 0.3s;
}

.step-item.active .step-text {
  color: #303133;
}

.step-item.current .step-text {
  color: #409eff;
  font-weight: 600;
}

.step-arrow {
  font-size: 16px;
  color: #c0c4cc;
}

.stage-area {
  padding: 0;
}

.stage-card {
  min-height: 400px;
  background: #ffffff;
  border: 1px solid #e4e7ed;
  border-radius: 8px;
}

.stage-card-fullscreen {
  min-height: calc(100vh - 70px);
  display: flex;
  flex-direction: column;
  margin: 0;
  border: none;
  border-radius: 0;
}

.stage-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 16px;
}

.header-info h2 {
  margin: 0 0 4px 0;
  font-size: 20px;
  font-weight: 600;
}

.header-info p {
  margin: 0;
  font-size: 13px;
  color: #909399;
}

.stage-body {
  padding: 20px 0;
}

.stats-row {
  display: flex;
  gap: 24px;
  justify-content: center;
  margin: 24px 0;
}

.stat-box {
  text-align: center;
  min-width: 140px;
  padding: 20px;
  background: #f5f7fa;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
  transition: all 0.3s ease;
}

.stat-box:hover {
  background: #ecf5ff;
  border-color: #c6e2ff;
  transform: translateY(-2px);
  box-shadow: 0 4px 12px rgba(64, 158, 255, 0.1);
}

.stat-label {
  font-size: 13px;
  color: #909399;
  margin-bottom: 8px;
  font-weight: 500;
}

.stat-value {
  font-size: 32px;
  font-weight: 600;
  color: #409eff;
}

.stage-body-fullscreen {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 0;
}

.action-buttons-inline {
  display: flex;
  justify-content: flex-end;
  flex-shrink: 0;
}

.action-area {
  text-align: center;
  padding: 20px 0;
  flex-shrink: 0;
}

.action-area h3 {
  margin: 0 0 16px 0;
  font-size: 16px;
  font-weight: 600;
}

.main-action-btn {
  width: 100%;
  height: 50px;
  font-size: 16px;
}

.hint-text {
  color: #909399;
  font-size: 13px;
  text-align: center;
  margin: 0 0 16px 0;
  line-height: 1.6;
}

.warning-hint {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 12px 20px;
  margin-bottom: 16px;
  background-color: #fef0f0;
  border: 1px solid #fbc4c4;
  border-radius: 8px;
  color: #f56c6c;
  font-size: 14px;
}

/* 角色卡片区域 */
.character-cards-area {
  margin: 24px 0;
}

.character-card {
  margin-bottom: 16px;
  border-radius: 12px;
  transition: all 0.4s cubic-bezier(0.4, 0, 0.2, 1);
  position: relative;
  background: linear-gradient(135deg, #ffffff 0%, #f8f9fa 100%);
  border: 2px solid transparent;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}

.character-card::before {
  content: "";
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 4px;
  background: linear-gradient(90deg, #409eff, #67c23a, #e6a23c);
  opacity: 0;
  transition: opacity 0.3s;
}

.character-card:hover {
  transform: translateY(-4px);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.12);
  border-color: #e4e7ed;
}

.character-card:hover::before {
  opacity: 1;
}

.character-card.has-image {
  background: linear-gradient(135deg, #f0f9ff 0%, #e8f4f8 100%);
  border-color: #67c23a;
}

.character-card.has-image::before {
  background: linear-gradient(90deg, #67c23a, #85ce61);
  opacity: 1;
}

.character-card.selected {
  background: linear-gradient(135deg, #ecf5ff 0%, #d9ecff 100%);
  border-color: #409eff;
  box-shadow: 0 4px 16px rgba(64, 158, 255, 0.25);
}

.character-card.selected::before {
  background: linear-gradient(90deg, #409eff, #66b1ff);
  opacity: 1;
}

.card-checkbox {
  position: absolute;
  top: 12px;
  right: 12px;
  z-index: 2;
  background: rgba(255, 255, 255, 0.9);
  backdrop-filter: blur(4px);
  padding: 4px;
  border-radius: 4px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
}

.batch-toolbar {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 12px 16px;
  margin-bottom: 20px;
  background: #ecf5ff;
  border-radius: 8px;
  border: 1px solid #d9ecff;
}

.batch-toolbar-compact {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 16px;
  background: #f5f7fa;
  border-radius: 6px;
  margin-bottom: 12px;
  flex-shrink: 0;
}

.toolbar-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.toolbar-right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.stats-compact {
  color: #909399;
  font-size: 13px;
  padding-right: 12px;
  border-right: 1px solid #dcdfe6;
}

.selection-info {
  color: #606266;
  font-size: 13px;
}

.character-cards-area-fullscreen {
  flex: 1;
  overflow-y: auto;
  padding-right: 8px;
}

.character-preview {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 220px;
  margin: -2px -2px 12px -2px;
  background: linear-gradient(135deg, #f5f7fa 0%, #e8eaf0 100%);
  position: relative;
  overflow: hidden;
}

.character-preview::before {
  content: "";
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: linear-gradient(
    135deg,
    rgba(64, 158, 255, 0.05) 0%,
    rgba(103, 194, 58, 0.05) 100%
  );
  pointer-events: none;
}

.character-preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.character-info {
  margin-bottom: 10px;
  padding: 0 4px;
  text-align: center;
}

.character-info h4 {
  margin: 0 0 6px 0;
  font-size: 14px;
  font-weight: 700;
  color: #303133;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
}

.character-info .desc {
  font-size: 12px;
  color: #606266;
  margin: 8px 0 0 0;
  line-height: 1.5;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  text-overflow: ellipsis;
  background: rgba(245, 247, 250, 0.5);
  padding: 6px 8px;
  border-radius: 6px;
  border-left: 3px solid #409eff;
}

.character-actions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 10px;
  padding: 0 4px 4px;
}

.character-actions .el-button {
  width: 100%;
  border-radius: 8px;
  font-weight: 500;
  transition: all 0.3s;
}

.character-actions .el-button--primary {
  background: linear-gradient(135deg, #409eff 0%, #66b1ff 100%);
  border: none;
}

.character-actions .el-button--primary:hover {
  background: linear-gradient(135deg, #66b1ff 0%, #409eff 100%);
  transform: translateY(-1px);
  box-shadow: 0 4px 12px rgba(64, 158, 255, 0.4);
}

.character-actions .el-button:not(.el-button--primary) {
  background: #ffffff;
  border: 1px solid #dcdfe6;
}

.character-actions .el-button:not(.el-button--primary):hover {
  background: #f5f7fa;
  border-color: #409eff;
  color: #409eff;
  transform: translateY(-1px);
}

/* 添加角色卡片样式 */
.add-character-card {
  cursor: pointer;
  border: 2px dashed #dcdfe6;
  background: linear-gradient(135deg, #fafbfc 0%, #f5f7fa 100%);
  transition: all 0.3s;
}

.add-character-card:hover {
  border-color: #409eff;
  background: linear-gradient(135deg, #ecf5ff 0%, #e6f2ff 100%);
  transform: translateY(-2px);
  box-shadow: 0 4px 16px rgba(64, 158, 255, 0.15);
}

.add-character-content {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 400px;
  gap: 16px;
}

.add-character-content .add-text {
  font-size: 16px;
  font-weight: 600;
  color: #606266;
  transition: color 0.3s;
}

.add-character-card:hover .add-text {
  color: #409eff;
}

.add-character-card:hover .el-icon {
  color: #409eff !important;
}

/* 角色库样式 */
.library-grid {
  max-height: 500px;
  overflow-y: auto;
}

.library-item {
  cursor: pointer;
  margin-bottom: 16px;
  transition: all 0.3s;
}

.library-item:hover {
  transform: translateY(-2px);
  box-shadow: 0 4px 12px rgba(64, 158, 255, 0.15);
  border-color: #409eff;
}

.library-image {
  width: 100%;
  height: 150px;
  object-fit: cover;
  border-radius: 4px;
  margin-bottom: 8px;
}

.library-info {
  text-align: center;
}

.library-name {
  font-size: 14px;
  font-weight: 600;
  color: #303133;
  margin-bottom: 4px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.navigation-buttons {
  display: flex;
  justify-content: center;
  gap: 20px;
  margin: 40px 0 20px;
}

/* 概览区域样式 */
.episode-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.episode-info h3 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: #303133;
}

.script-content-display {
  width: 100%;
}

.script-display :deep(.el-textarea__inner) {
  background: #fafafa;
  border: 1px solid #e4e7ed;
  font-family: "Monaco", "Menlo", "Ubuntu Mono", monospace;
  line-height: 1.8;
}

.overview-section {
  margin-top: 24px;
}

.overview-section h3 {
  margin: 16px 0 12px 0;
  font-size: 16px;
  font-weight: 600;
  color: #303133;
}

.action-buttons {
  display: flex;
  gap: 12px;
  justify-content: center;
  margin: 20px 0;
}

/* 分镜列表样式 */
.shots-list {
  width: 100%;
}

.shots-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.shots-header h3 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: #303133;
}

.empty-shots {
  padding: 60px 0;
}

/* 创建章节提示 */
.create-chapter-prompt {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 500px;
}

.overview-content {
  background: #fafafa;
  padding: 16px;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
}

.overview-item {
  margin-bottom: 12px;
  line-height: 1.8;
}

.overview-item:last-child {
  margin-bottom: 0;
}

.overview-item .label {
  font-weight: 600;
  color: #606266;
  margin-right: 8px;
}

.overview-item .value {
  color: #303133;
}

.character-list {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 16px;
  background: #fafafa;
  border-radius: 8px;
  border: 1px solid #e4e7ed;
}

.character-tag {
  padding: 8px 16px;
}

.action-buttons {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: center;
}

/* 剧本生成表单样式 */
.generation-form {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 12px 16px;
  gap: 10px;
}

.script-input-header {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  flex-shrink: 0;
}

.script-textarea {
  font-family: "Monaco", "Menlo", "Consolas", monospace;
  font-size: 14px;
  line-height: 1.6;
}

.script-textarea-fullscreen {
  flex: 1;
  display: flex;
  flex-direction: column;
}

:deep(.script-textarea-fullscreen .el-textarea) {
  height: 100%;
  display: flex;
  flex-direction: column;
}

:deep(.script-textarea-fullscreen .el-textarea__inner) {
  flex: 1;
  height: 100% !important;
  min-height: 700px !important;
  resize: none;
}

:deep(.script-textarea .el-textarea__inner) {
  background: #ffffff;
  color: #303133;
  border: 1px solid #dcdfe6;
  border-radius: 6px;
  padding: 16px;
  font-size: 15px;
  line-height: 1.8;
}

:deep(.script-textarea .el-textarea__inner:focus) {
  border-color: #409eff;
  box-shadow: 0 0 0 2px rgba(64, 158, 255, 0.1);
}
</style>
