<template>
  <el-dialog
    v-model="visible"
    :title="$t('aiConfig.title')"
    width="min(900px, 94vw)"
    :close-on-click-modal="false"
    destroy-on-close
    class="ai-config-dialog"
  >
    <!-- Dialog Header Actions -->
    <template #header>
      <div class="dialog-header">
        <span class="dialog-title">{{ $t("aiConfig.title") }}</span>
        <div class="header-actions">
          <el-button type="success" size="small" @click="showQuickSetupDialog">
            <el-icon><MagicStick /></el-icon>
            <span>{{ isVi ? 'Cấu hình nhanh ChatFire' : 'Quick Setup ChatFire' }}</span>
          </el-button>
          <el-button type="primary" size="small" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            <span>{{ $t("aiConfig.addConfig") }}</span>
          </el-button>
        </div>
      </div>
    </template>

    <!-- Tabs -->
    <el-tabs
      v-model="activeTab"
      @tab-change="handleTabChange"
      class="config-tabs"
    >
      <el-tab-pane :label="$t('aiConfig.tabs.text')" name="text">
        <ConfigList
          :configs="configs"
          :loading="loading"
          :show-test-button="true"
          @edit="handleEdit"
          @delete="handleDelete"
          @toggle-active="handleToggleActive"
          @test="handleTest"
        />
      </el-tab-pane>

      <el-tab-pane :label="$t('aiConfig.tabs.image')" name="image">
        <ConfigList
          :configs="configs"
          :loading="loading"
          :show-test-button="false"
          @edit="handleEdit"
          @delete="handleDelete"
          @toggle-active="handleToggleActive"
        />
      </el-tab-pane>

      <el-tab-pane :label="$t('aiConfig.tabs.video')" name="video">
        <ConfigList
          :configs="configs"
          :loading="loading"
          :show-test-button="false"
          @edit="handleEdit"
          @delete="handleDelete"
          @toggle-active="handleToggleActive"
        />
      </el-tab-pane>
    </el-tabs>

    <!-- Quick Setup Dialog -->
    <el-dialog
      v-model="quickSetupVisible"
      :title="isVi ? 'Cấu hình nhanh (Quick Setup)' : 'Quick Setup'"
      width="min(500px, 92vw)"
      :close-on-click-modal="false"
      append-to-body
    >
      <div class="quick-setup-info">
        <p>{{ isVi ? 'Hệ thống sẽ tự động tạo các cấu hình sau:' : 'The following configurations will be created automatically:' }}</p>
        <ul>
          <li>
            <strong>{{ isVi ? 'Dịch vụ Văn bản' : 'Text Service' }}</strong>: {{ providerConfigs.text[1].models[0] }}
          </li>
          <li>
            <strong>{{ isVi ? 'Dịch vụ Hình ảnh' : 'Image Service' }}</strong>: {{ providerConfigs.image[1].models[0] }}
          </li>
          <li>
            <strong>{{ isVi ? 'Dịch vụ Video' : 'Video Service' }}</strong>: {{ providerConfigs.video[1].models[0] }}
          </li>
        </ul>
        <p class="quick-setup-tip">Base URL: https://api.chatfire.site/v1</p>
      </div>
      <el-form label-width="80px">
        <el-form-item label="API Key" required>
          <el-input
            v-model="quickSetupApiKey"
            type="password"
            show-password
            :placeholder="isVi ? 'Nhập ChatFire API Key của bạn' : 'Enter your ChatFire API Key'"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <div class="quick-setup-footer">
          <a
            href="https://api.chatfire.site/login?inviteCode=C4453345"
            target="_blank"
            class="register-link"
          >
            {{ isVi ? 'Chưa có API Key? Đăng ký tại đây' : 'No API Key? Register here' }}
          </a>
          <div class="footer-buttons">
            <el-button @click="quickSetupVisible = false">{{ $t('common.close') }}</el-button>
            <el-button
              type="primary"
              @click="handleQuickSetup"
              :loading="quickSetupLoading"
            >
              {{ $t('common.confirm') }}
            </el-button>
          </div>
        </div>
      </template>
    </el-dialog>

    <!-- Edit/Create Sub-Dialog -->
    <el-dialog
      v-model="editDialogVisible"
      :title="isEdit ? $t('aiConfig.editConfig') : $t('aiConfig.addConfig')"
      width="min(620px, 92vw)"
      :close-on-click-modal="false"
      append-to-body
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-form-item :label="$t('aiConfig.form.name')" prop="name">
          <el-input
            v-model="form.name"
            :placeholder="$t('aiConfig.form.namePlaceholder')"
          />
        </el-form-item>

        <el-form-item :label="$t('aiConfig.form.provider')" prop="provider">
          <el-select
            v-model="form.provider"
            :placeholder="$t('aiConfig.form.providerPlaceholder')"
            @change="handleProviderChange"
            style="width: 100%"
          >
            <el-option
              v-for="provider in availableProviders"
              :key="provider.id"
              :label="provider.name"
              :value="provider.id"
              :disabled="provider.disabled"
            />
          </el-select>
          <div class="form-tip">{{ $t("aiConfig.form.providerTip") }}</div>
        </el-form-item>

        <el-form-item :label="$t('aiConfig.form.priority')" prop="priority">
          <el-input-number
            v-model="form.priority"
            :min="0"
            :max="100"
            :step="1"
            style="width: 100%"
          />
          <div class="form-tip">{{ $t("aiConfig.form.priorityTip") }}</div>
        </el-form-item>

        <el-form-item :label="$t('aiConfig.form.model')" prop="model">
          <el-select
            v-model="form.model"
            :placeholder="$t('aiConfig.form.modelPlaceholder')"
            multiple
            filterable
            allow-create
            default-first-option
            collapse-tags
            collapse-tags-tooltip
            style="width: 100%"
          >
            <el-option
              v-for="model in availableModels"
              :key="model"
              :label="model"
              :value="model"
            />
          </el-select>
          <div class="form-tip">{{ $t("aiConfig.form.modelTip") }}</div>
        </el-form-item>

        <el-form-item :label="$t('aiConfig.form.baseUrl')" prop="base_url">
          <el-input
            v-model="form.base_url"
            :placeholder="$t('aiConfig.form.baseUrlPlaceholder')"
          />
          <div class="form-tip">
            {{ $t("aiConfig.form.baseUrlTip") }}
            <br />
            {{ $t("aiConfig.form.fullEndpoint") }}: {{ fullEndpointExample }}
          </div>
        </el-form-item>

        <el-form-item :label="$t('aiConfig.form.apiKey')" prop="api_key">
          <el-input
            v-model="form.api_key"
            type="password"
            show-password
            :placeholder="$t('aiConfig.form.apiKeyPlaceholder')"
          />
          <div class="form-tip">
            {{ $t("aiConfig.form.apiKeyTip") }}
            <br />
            <span v-if="form.provider === 'pollinations'">
              {{ isVi ? 'Bắt buộc dùng Secret Key (sk_...) tại:' : 'Requires a Secret Key (sk_...) from:' }}
              <a href="https://enter.pollinations.ai/keys" target="_blank">Pollinations Keys</a>
              ({{ isVi ? 'không dùng pk_' : 'do not use pk_' }})
            </span>
            <span v-else-if="form.provider === 'huggingface'">
              {{ isVi ? 'Lấy Access Token miễn phí tại:' : 'Get a free Access Token at:' }}
              <a href="https://huggingface.co/settings/tokens" target="_blank">HF Settings</a>
            </span>
            <span v-else-if="form.provider === 'fal'">
              {{ isVi ? 'Lấy API Key fal.ai tại:' : 'Get your fal.ai API Key at:' }}
              <a href="https://fal.ai/dashboard/keys" target="_blank">fal.ai Keys</a>
            </span>
            <span v-else-if="form.provider === 'comfyui'">
              {{ isVi ? 'Để trống hoặc nhập "free" nếu ComfyUI không bật auth.' : 'Leave blank or enter "free" if ComfyUI has no auth.' }}
            </span>
          </div>
        </el-form-item>

        <el-form-item
          v-if="form.provider === 'comfyui'"
          :label="isVi ? 'Workflow JSON' : 'Workflow JSON'"
        >
          <el-input
            v-model="form.settings"
            type="textarea"
            :rows="5"
            placeholder='{"1":{"inputs":{"text":"{{PROMPT}}","seed":{{SEED}}}}}'
          />
          <div class="form-tip">{{ comfyuiWorkflowTip }}</div>
        </el-form-item>

        <el-form-item v-if="isEdit" :label="$t('aiConfig.form.isActive')">
          <el-switch v-model="form.is_active" />
        </el-form-item>
      </el-form>

      <template #footer>
        <div class="quick-setup-footer">
          <a
            href="https://api.chatfire.site/login?inviteCode=C4453345"
            target="_blank"
            class="register-link"
          >
            {{ isVi ? 'Chưa có API Key? Đăng ký tại đây' : 'No API Key? Register here' }}
          </a>
          <div class="footer-buttons">
            <el-button @click="editDialogVisible = false">{{
              $t("common.cancel")
            }}</el-button>
            <el-button
              v-if="form.service_type === 'text'"
              @click="testConnection"
              :loading="testing"
              >{{ $t("aiConfig.actions.test") }}</el-button
            >
            <el-button
              type="primary"
              @click="handleSubmit"
              :loading="submitting"
            >
              {{ isEdit ? $t("common.save") : $t("common.create") }}
            </el-button>
          </div>
        </div>
      </template>
    </el-dialog>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch } from "vue";
import { useI18n } from "vue-i18n";
import {
  ElMessage,
  ElMessageBox,
  type FormInstance,
  type FormRules,
} from "element-plus";
import { Plus, MagicStick } from "@element-plus/icons-vue";
import { aiAPI } from "@/api/ai";
import { providerConfigs } from "@/constants/aiProviders";
import type {
  AIServiceConfig,
  AIServiceType,
  CreateAIConfigRequest,
  UpdateAIConfigRequest,
} from "@/types/ai";
import ConfigList from "@/views/settings/components/ConfigList.vue";

const props = defineProps<{
  modelValue: boolean;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: boolean];
  "config-updated": [];
}>();

const visible = computed({
  get: () => props.modelValue,
  set: (val) => emit("update:modelValue", val),
});

const activeTab = ref<AIServiceType>("text");
const loading = ref(false);
const configs = ref<AIServiceConfig[]>([]);
const editDialogVisible = ref(false);
const isEdit = ref(false);
const editingId = ref<number>();
const formRef = ref<FormInstance>();
const submitting = ref(false);
const testing = ref(false);
const quickSetupVisible = ref(false);
const quickSetupApiKey = ref("");
const quickSetupLoading = ref(false);

const { locale } = useI18n();
const isVi = computed(() => locale.value === "vi-VN");
const comfyuiWorkflowTip = computed(() =>
  isVi.value
    ? "Dán API workflow JSON từ ComfyUI. Hỗ trợ placeholder: {{PROMPT}}, {{IMAGE}}, {{SEED}}, {{WIDTH}}, {{HEIGHT}}, {{DURATION}}"
    : "Paste ComfyUI API workflow JSON. Supported placeholders: {{PROMPT}}, {{IMAGE}}, {{SEED}}, {{WIDTH}}, {{HEIGHT}}, {{DURATION}}",
);

const form = reactive<
  CreateAIConfigRequest & { is_active?: boolean; provider?: string; settings?: string }
>({
  service_type: "text",
  provider: "",
  name: "",
  base_url: "",
  api_key: "",
  model: [],
  priority: 0,
  is_active: true,
  settings: "",
});

// Provider & model configurations imported from @/constants/aiProviders

// 当前可用的Nhà cung cấp列表（显示所有配置的Nhà cung cấp）
const availableProviders = computed(() => {
  // 返回当前service_type下的所有Nhà cung cấp
  return providerConfigs[form.service_type] || [];
});

// 当前可用的Mô hình列表（从预定义配置中获取）
const availableModels = computed(() => {
  if (!form.provider || !form.service_type) return [];

  // 从预定义配置中查找当前Nhà cung cấp的Mô hình列表
  const providerConfig = providerConfigs[form.service_type]?.find(
    (p) => p.id === form.provider,
  );

  return providerConfig?.models || [];
});

const fullEndpointExample = computed(() => {
  const baseUrl = form.base_url || "https://api.example.com";
  const provider = form.provider;
  const serviceType = form.service_type;

  let endpoint = "";

  if (serviceType === "text") {
    if (provider === "gemini" || provider === "google") {
      endpoint = "/v1beta/models/{model}:generateContent";
    } else {
      endpoint = "/chat/completions";
    }
  } else if (serviceType === "image") {
    if (provider === "gemini" || provider === "google") {
      endpoint = "/v1beta/models/{model}:generateContent";
    } else {
      endpoint = "/images/generations";
    }
  } else if (serviceType === "video") {
    if (provider === "chatfire") {
      endpoint = "/video/generations";
    } else if (
      provider === "doubao" ||
      provider === "volcengine" ||
      provider === "volces"
    ) {
      endpoint = "/contents/generations/tasks";
    } else if (provider === "minimax") {
      endpoint = "/video_generation";
    } else if (provider === "pollinations") {
      endpoint = serviceType === "text" ? "/v1/chat/completions" : "/video/{prompt}";
    } else if (provider === "huggingface") {
      endpoint = "/{model}";
    } else if (provider === "json2video") {
      endpoint = "/render";
    } else if (provider === "fal") {
      endpoint = "/{model}";
    } else if (provider === "comfyui") {
      endpoint = "/prompt";
    } else {
      endpoint = "/video/generations";
    }
  }

  return baseUrl + endpoint;
});

const rules: FormRules = {
  name: [{ required: true, message: () => isVi.value ? "Vui lòng nhập tên cấu hình" : "Please enter config name", trigger: "blur" }],
  provider: [{ required: true, message: () => isVi.value ? "Vui lòng chọn nhà cung cấp" : "Please select provider", trigger: "change" }],
  base_url: [
    { required: true, message: () => isVi.value ? "Vui lòng nhập Base URL" : "Please enter Base URL", trigger: "blur" },
    { type: "url", message: () => isVi.value ? "Vui lòng nhập URL đúng định dạng" : "Please enter a valid URL", trigger: "blur" },
  ],
  api_key: [
    {
      trigger: "blur",
      validator: (rule: any, value: any, callback: any) => {
        if (form.provider === "pollinations" || form.provider === "comfyui") {
          callback();
        } else if (!value || !value.trim()) {
          callback(new Error(isVi.value ? "Vui lòng nhập API Key" : "Please enter API Key"));
        } else {
          callback();
        }
      },
    },
  ],
  model: [
    {
      required: true,
      message: "Vui lòng chọn ít nhất một mô hình",
      trigger: "change",
      validator: (rule: any, value: any, callback: any) => {
        if (Array.isArray(value) && value.length > 0) {
          callback();
        } else if (typeof value === "string" && value.length > 0) {
          callback();
        } else {
          callback(new Error("Vui lòng chọn ít nhất một mô hình"));
        }
      },
    },
  ],
};

const loadConfigs = async () => {
  loading.value = true;
  try {
    configs.value = await aiAPI.list(activeTab.value);
  } catch (error: any) {
    ElMessage.error(error.message || "Tải thất bại");
  } finally {
    loading.value = false;
  }
};

const generateConfigName = (
  provider: string,
  serviceType: AIServiceType,
): string => {
  const providerNames: Record<string, string> = {
    chatfire: "ChatFire",
    openai: "OpenAI",
    gemini: "Gemini",
    google: "Google",
  };

  const serviceNames: Record<AIServiceType, string> = {
    text: "Văn bản",
    image: "Hình ảnh",
    video: "Video",
  };

  const randomNum = Math.floor(Math.random() * 10000)
    .toString()
    .padStart(4, "0");
  const providerName = providerNames[provider] || provider;
  const serviceName = serviceNames[serviceType] || serviceType;

  return `${providerName}-${serviceName}-${randomNum}`;
};

const showCreateDialog = () => {
  isEdit.value = false;
  editingId.value = undefined;
  resetForm();
  form.service_type = activeTab.value;
  form.provider = "chatfire";
  form.base_url = "https://api.chatfire.site/v1";
  form.name = generateConfigName("chatfire", activeTab.value);
  // 图片Mô hình配置默认 nano
  if (activeTab.value === "image") {
    form.model = ["nano-banana-pro"];
  }
  editDialogVisible.value = true;
};

const handleEdit = (config: AIServiceConfig) => {
  isEdit.value = true;
  editingId.value = config.id;

  Object.assign(form, {
    service_type: config.service_type,
    provider: config.provider || "chatfire",
    name: config.name,
    base_url: config.base_url,
    api_key: config.api_key,
    model: Array.isArray(config.model) ? config.model : [config.model],
    priority: config.priority || 0,
    is_active: config.is_active,
    endpoint: config.endpoint || "",
    settings: (config as any).settings || "",
  });
  editDialogVisible.value = true;
};

const handleDelete = async (config: AIServiceConfig) => {
  try {
    await ElMessageBox.confirm("Bạn có chắc chắn muốn xóa cấu hình này?", "Cảnh báo", {
      confirmButtonText: "Xác nhận",
      cancelButtonText: "Hủy",
      type: "warning",
    });

    await aiAPI.delete(config.id);
    ElMessage.success("Xóa thành công");
    loadConfigs();
  } catch (error: any) {
    if (error !== "cancel") {
      ElMessage.error(error.message || "Xóa thất bại");
    }
  }
};

const handleToggleActive = async (config: AIServiceConfig) => {
  try {
    const newActiveState = !config.is_active;
    await aiAPI.update(config.id, { is_active: newActiveState });
    ElMessage.success(newActiveState ? "Đã bật cấu hình" : "Đã tắt cấu hình");
    await loadConfigs();
  } catch (error: any) {
    ElMessage.error(error.message || "Thao tác thất bại");
  }
};

const testConnection = async () => {
  if (!formRef.value) return;

  const valid = await formRef.value.validate().catch(() => false);
  if (!valid) return;

  testing.value = true;
  try {
    await aiAPI.testConnection({
      base_url: form.base_url,
      api_key: form.api_key,
      model: form.model,
      provider: form.provider,
      endpoint: form.endpoint,
    });
    ElMessage.success("Kết nối thành công!");
  } catch (error: any) {
    ElMessage.error(error.message || "Kết nối thất bại");
  } finally {
    testing.value = false;
  }
};

const handleTest = async (config: AIServiceConfig) => {
  testing.value = true;
  try {
    await aiAPI.testConnection({
      base_url: config.base_url,
      api_key: config.api_key,
      model: config.model,
      provider: config.provider,
      endpoint: config.endpoint,
    });
    ElMessage.success("Kết nối thành công!");
  } catch (error: any) {
    ElMessage.error(error.message || "Kết nối thất bại");
  } finally {
    testing.value = false;
  }
};

const handleSubmit = async () => {
  if (!formRef.value) return;

  await formRef.value.validate(async (valid) => {
    if (!valid) return;

    submitting.value = true;
    try {
      if (isEdit.value && editingId.value) {
        const updateData: UpdateAIConfigRequest = {
          name: form.name,
          provider: form.provider,
          base_url: form.base_url,
          api_key: form.api_key,
          model: form.model,
          priority: form.priority,
          is_active: form.is_active,
          settings: form.settings || "",
        };
        await aiAPI.update(editingId.value, updateData);
        ElMessage.success("Cập nhật thành công");
      } else {
        await aiAPI.create(form);
        ElMessage.success("Tạo thành công");
      }

      editDialogVisible.value = false;
      loadConfigs();
      emit("config-updated");
    } catch (error: any) {
      ElMessage.error(error.message || "Thao tác thất bại");
    } finally {
      submitting.value = false;
    }
  });
};

const handleTabChange = (tabName: string | number) => {
  activeTab.value = tabName as AIServiceType;
  loadConfigs();
};

const handleProviderChange = () => {
  form.model = [];

  // 根据Nhà cung cấp自动设置 Base URL
  if (form.provider === "gemini" || form.provider === "google") {
    form.base_url = "https://generativelanguage.googleapis.com";
  } else if (form.provider === "minimax") {
    form.base_url = "https://api.minimaxi.com/v1";
  } else if (form.provider === "volces" || form.provider === "volcengine") {
    form.base_url = "https://ark.cn-beijing.volces.com/api/v3";
  } else if (form.provider === "openai") {
    form.base_url = "https://api.openai.com/v1";
  } else if (form.provider === "pollinations") {
    form.base_url = "https://gen.pollinations.ai";
    if (form.service_type === "text") {
      form.endpoint = "/v1/chat/completions";
      form.model = ["openai"];
    } else if (form.service_type === "video") {
      form.model = ["alibaba/wan-2.2-fast"];
    }
    form.api_key = "";
  } else if (form.provider === "aihorde") {
    form.base_url = "https://aihorde.net/api/v2";
    form.api_key = "0000000000";
  } else if (form.provider === "huggingface") {
    form.base_url = "https://router.huggingface.co/hf-inference/models";
  } else if (form.provider === "json2video") {
    form.base_url = "https://api.json2video.com/v1";
  } else if (form.provider === "fal") {
    form.base_url = "https://queue.fal.run";
    form.model = ["fal-ai/wan/v2.1/text-to-video"];
  } else if (form.provider === "comfyui") {
    form.base_url = "http://localhost:8188";
    form.api_key = "free";
    form.model = ["wan2.1"];
  } else {
    // chatfire 和其他Nhà cung cấp
    form.base_url = "https://api.chatfire.site/v1";
  }

  if (!isEdit.value) {
    form.name = generateConfigName(form.provider, form.service_type);
  }
};

const resetForm = () => {
  const serviceType = form.service_type || "text";
  Object.assign(form, {
    service_type: serviceType,
    provider: "",
    name: "",
    base_url: "",
    api_key: "",
    model: [],
    priority: 0,
    is_active: true,
    endpoint: "",
    settings: "",
  });
  formRef.value?.resetFields();
};

const showQuickSetupDialog = () => {
  quickSetupApiKey.value = "";
  quickSetupVisible.value = true;
};

const handleQuickSetup = async () => {
  if (!quickSetupApiKey.value.trim()) {
    ElMessage.warning("Vui lòng nhập API Key");
    return;
  }

  quickSetupLoading.value = true;
  const baseUrl = "https://api.chatfire.site/v1";
  const apiKey = quickSetupApiKey.value.trim();

  try {
    // 加载所有类型的配置，检查是否已存在相同 baseUrl 的配置
    const [textConfigs, imageConfigs, videoConfigs] = await Promise.all([
      aiAPI.list("text"),
      aiAPI.list("image"),
      aiAPI.list("video"),
    ]);

    const createdServices: string[] = [];
    const skippedServices: string[] = [];

    // 创建文本配置（如果不存在）
    const existingTextConfig = textConfigs.find((c) => c.base_url === baseUrl);
    if (!existingTextConfig) {
      const textProvider = providerConfigs.text.find(
        (p) => p.id === "chatfire",
      )!;
      await aiAPI.create({
        service_type: "text",
        provider: "chatfire",
        name: generateConfigName("chatfire", "text"),
        base_url: baseUrl,
        api_key: apiKey,
        model: [textProvider.models[0]],
        priority: 0,
      });
      createdServices.push("Văn bản");
    } else {
      skippedServices.push("Văn bản");
    }

    // 创建图片配置（如果不存在）
    const existingImageConfig = imageConfigs.find(
      (c) => c.base_url === baseUrl,
    );
    if (!existingImageConfig) {
      const imageProvider = providerConfigs.image.find(
        (p) => p.id === "chatfire",
      )!;
      await aiAPI.create({
        service_type: "image",
        provider: "chatfire",
        name: generateConfigName("chatfire", "image"),
        base_url: baseUrl,
        api_key: apiKey,
        model: [imageProvider.models[0]],
        priority: 0,
      });
      createdServices.push("Hình ảnh");
    } else {
      skippedServices.push("Hình ảnh");
    }

    // 创建视频配置（如果不存在）
    const existingVideoConfig = videoConfigs.find(
      (c) => c.base_url === baseUrl,
    );
    if (!existingVideoConfig) {
      const videoProvider = providerConfigs.video.find(
        (p) => p.id === "chatfire",
      )!;
      await aiAPI.create({
        service_type: "video",
        provider: "chatfire",
        name: generateConfigName("chatfire", "video"),
        base_url: baseUrl,
        api_key: apiKey,
        model: [videoProvider.models[0]],
        priority: 0,
      });
      createdServices.push("Video");
    } else {
      skippedServices.push("Video");
    }

    // 显示结果消息
    if (createdServices.length > 0 && skippedServices.length > 0) {
      ElMessage.success(
        `Đã tạo ${createdServices.join(", ")} cấu hình. ${skippedServices.join(", ")} đã tồn tại trước đó.`,
      );
    } else if (createdServices.length > 0) {
      ElMessage.success(
        `Cấu hình nhanh thành công! Đã tạo ${createdServices.join("、")} cấu hình dịch vụ`,
      );
    } else {
      ElMessage.info("Tất cả cấu hình đã tồn tại, không cần tạo lại");
    }

    quickSetupVisible.value = false;
    loadConfigs();
    if (createdServices.length > 0) {
      emit("config-updated");
    }
  } catch (error: any) {
    ElMessage.error(error.message || "Cấu hình thất bại");
  } finally {
    quickSetupLoading.value = false;
  }
};

// Load configs when dialog opens
watch(visible, (val) => {
  if (val) {
    loadConfigs();
  }
});
</script>

<style scoped>
.ai-config-dialog :deep(.el-dialog__header) {
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-primary);
  margin-right: 0;
}

.dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  width: 100%;
  padding-right: 32px;
  box-sizing: border-box;
}

.header-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.quick-setup-info {
  margin-bottom: 16px;
  padding: 12px 16px;
  background: var(--bg-secondary);
  border-radius: 8px;
  font-size: 14px;
  color: var(--text-primary);

  p {
    margin: 0 0 8px 0;
  }

  ul {
    margin: 8px 0;
    padding-left: 20px;
  }

  li {
    margin: 4px 0;
    color: var(--text-secondary);
  }

  .quick-setup-tip {
    margin-top: 12px;
    font-size: 12px;
    color: var(--text-muted);
  }
}

.quick-setup-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
}

.register-link {
  font-size: 12px;
  color: var(--text-muted);
  text-decoration: none;
  transition: color 0.2s;

  &:hover {
    color: var(--accent);
  }
}

.footer-buttons {
  display: flex;
  gap: 8px;
}

.dialog-title {
  font-size: 1.125rem;
  font-weight: 600;
  color: var(--text-primary);
}

.ai-config-dialog :deep(.el-dialog__body) {
  padding: 20px;
  max-height: 60vh;
  overflow-y: auto;
}

.config-tabs {
  margin: 0;
}

.form-tip {
  font-size: 0.75rem;
  color: var(--text-muted);
  margin-top: 0.25rem;
  word-break: break-all;
  overflow-wrap: break-word;
  line-height: 1.5;
}

/* Dark mode */
.dark .ai-config-dialog :deep(.el-dialog) {
  background: var(--bg-card);
}

.dark .ai-config-dialog :deep(.el-dialog__header) {
  background: var(--bg-card);
}

.dark :deep(.el-form-item__label) {
  color: var(--text-primary);
}

.dark :deep(.el-input__wrapper) {
  background: var(--bg-secondary);
  box-shadow: 0 0 0 1px var(--border-primary) inset;
}

.dark :deep(.el-input__inner) {
  color: var(--text-primary);
}

.dark :deep(.el-select .el-input__wrapper) {
  background: var(--bg-secondary);
}
</style>
